package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

const pinFile = ".smokeforge-pin.json"

// pin records which release a cache entry holds, so cached loads report the
// same concrete tag and archive checksum as the download that filled them.
type pin struct {
	Tag           string `json:"tag"`
	ArchiveSHA256 string `json:"archiveSHA256"`
}

func writePin(dir string, p pin) error {
	data, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode registry pin: %w", err)
	}

	if err := os.WriteFile(filepath.Join(dir, pinFile), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write registry pin: %w", err)
	}

	return nil
}

func readPin(dir string) (pin, error) {
	data, err := os.ReadFile(filepath.Join(dir, pinFile)) //nolint:gosec // dir is a controlled cache path.
	if err != nil {
		return pin{}, fmt.Errorf("read registry pin: %w", err)
	}

	var p pin
	if err := json.Unmarshal(data, &p); err != nil {
		return pin{}, fmt.Errorf("parse registry pin: %w", err)
	}

	if !tagPattern.MatchString(p.Tag) || p.ArchiveSHA256 == "" {
		return pin{}, fmt.Errorf("invalid registry pin in %q", dir)
	}

	return p, nil
}

// tagFromReleaseURL extracts the tag from a release asset URL of the form
// <source>/download/<tag>/<asset>, such as the target of GitHub's
// releases/latest redirect. It returns "" for any other URL.
func tagFromReleaseURL(source, raw string) string {
	base, err := url.Parse(strings.TrimSuffix(source, "/"))
	if err != nil {
		return ""
	}

	target, err := url.Parse(raw)
	if err != nil || target.Scheme != base.Scheme || target.Host != base.Host {
		return ""
	}

	rest, found := strings.CutPrefix(target.Path, base.Path+"/download/")
	if !found {
		return ""
	}

	parts := strings.Split(rest, "/")
	if len(parts) != 2 {
		return ""
	}

	tag, asset := parts[0], parts[1]
	if tag == latestTag || !tagPattern.MatchString(tag) {
		return ""
	}

	if asset != checksumFileName && asset != archiveFileName {
		return ""
	}

	return tag
}

// localCommit returns the git HEAD of a local registry, suffixed "-dirty"
// when the registry directory has uncommitted changes. It returns "" when
// git is unavailable or dir is not inside a repository.
func localCommit(ctx context.Context, dir string) string {
	head, err := gitOutput(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return ""
	}

	commit := strings.TrimSpace(head)

	status, err := gitOutput(ctx, dir, "status", "--porcelain", "--", ".")
	if err != nil {
		return ""
	}

	if strings.TrimSpace(status) != "" {
		commit += "-dirty"
	}

	return commit
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"--no-optional-locks", "-C", dir}, args...)

	//nolint:gosec // fixed git subcommands; dir is the user's registry path.
	out, err := exec.CommandContext(ctx, "git", full...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", path.Base(args[0]), err)
	}

	return string(out), nil
}
