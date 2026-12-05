package registry

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type latestServer struct {
	url      string
	checksum string
}

func newLatestServer(t *testing.T, redirect bool) latestServer {
	t.Helper()

	archive := buildArchive(t, []archiveEntry{
		{name: "registry/manifest.yaml", body: remoteManifest, typeflag: tar.TypeReg},
	})
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:])

	serveArchive := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }
	serveChecksum := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, checksum+"  registry.tar.gz\n")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/releases/download/v1.2.3/registry.tar.gz", serveArchive)
	mux.HandleFunc("/releases/download/v1.2.3/registry.sha256", serveChecksum)

	if redirect {
		mux.HandleFunc("/releases/latest/download/registry.sha256", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/releases/download/v1.2.3/registry.sha256", http.StatusFound)
		})
	} else {
		mux.HandleFunc("/releases/latest/download/registry.sha256", serveChecksum)
		mux.HandleFunc("/releases/latest/download/registry.tar.gz", serveArchive)
	}

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return latestServer{url: server.URL + "/releases", checksum: checksum}
}

func TestLoadRemotePinsLatest(t *testing.T) {
	t.Parallel()

	t.Run("resolves latest to the redirected release tag", func(t *testing.T) {
		t.Parallel()

		server := newLatestServer(t, true)
		opts := Options{Source: server.url, CacheDir: t.TempDir()}

		res, err := Load(t.Context(), opts)
		if err != nil {
			t.Fatalf("load: %v", err)
		}

		assertPin(t, res, "v1.2.3", server.checksum)

		cached, err := Load(t.Context(), opts)
		if err != nil {
			t.Fatalf("cached load: %v", err)
		}

		if !cached.FromCache {
			t.Fatal("second load must be served from cache")
		}

		assertPin(t, cached, "v1.2.3", server.checksum)
	})

	t.Run("keeps latest when the server does not redirect", func(t *testing.T) {
		t.Parallel()

		server := newLatestServer(t, false)

		res, err := Load(t.Context(), Options{Source: server.url, CacheDir: t.TempDir()})
		if err != nil {
			t.Fatalf("load: %v", err)
		}

		assertPin(t, res, "latest", server.checksum)
	})

	t.Run("records the checksum of an explicit tag", func(t *testing.T) {
		t.Parallel()

		server := newLatestServer(t, true)
		opts := Options{Source: server.url, Tag: "v1.2.3", CacheDir: t.TempDir()}

		res, err := Load(t.Context(), opts)
		if err != nil {
			t.Fatalf("load: %v", err)
		}

		assertPin(t, res, "v1.2.3", server.checksum)

		opts.Offline = true

		cached, err := Load(t.Context(), opts)
		if err != nil {
			t.Fatalf("offline load: %v", err)
		}

		assertPin(t, cached, "v1.2.3", server.checksum)
	})

	t.Run("refresh resolves latest", func(t *testing.T) {
		t.Parallel()

		server := newLatestServer(t, true)

		res, err := Refresh(t.Context(), Options{Source: server.url, CacheDir: t.TempDir()})
		if err != nil {
			t.Fatalf("refresh: %v", err)
		}

		assertPin(t, res, "v1.2.3", server.checksum)
	})
}

func TestTagFromReleaseURL(t *testing.T) {
	t.Parallel()

	base := "https://github.com/acme/registry/releases"

	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "download url", url: base + "/download/v0.10.1/registry.sha256", want: "v0.10.1"},
		{name: "other host", url: "https://objects.example.com/v0.10.1/registry.sha256", want: ""},
		{name: "latest", url: base + "/latest/download/registry.sha256", want: ""},
		{name: "unsafe tag", url: base + "/download/..%2Fx/registry.sha256", want: ""},
		{name: "other asset", url: base + "/download/v1/other.txt", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tagFromReleaseURL(base, tt.url); got != tt.want {
				t.Fatalf("tag = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadLocalRecordsGitCommit(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	dir := writeLocalRegistry(t)
	runGit(t, dir, "init", "--quiet")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "init")
	head := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	res, err := Load(t.Context(), Options{Source: dir})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if res.Commit != head {
		t.Fatalf("commit = %q, want %q", res.Commit, head)
	}

	if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	dirty, err := Load(t.Context(), Options{Source: dir})
	if err != nil {
		t.Fatalf("dirty load: %v", err)
	}

	if dirty.Commit != head+"-dirty" {
		t.Fatalf("commit = %q, want %q", dirty.Commit, head+"-dirty")
	}
}

func TestLoadLocalWithoutGitHasNoCommit(t *testing.T) {
	t.Parallel()

	res, err := Load(t.Context(), Options{Source: writeLocalRegistry(t)})
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if res.Commit != "" || res.ArchiveSHA256 != "" {
		t.Fatalf("commit/archive = %q/%q, want empty", res.Commit, res.ArchiveSHA256)
	}
}

func assertPin(t *testing.T, res *Result, tag, checksum string) {
	t.Helper()

	if res.Tag != tag {
		t.Fatalf("tag = %q, want %q", res.Tag, tag)
	}

	if res.ArchiveSHA256 != checksum {
		t.Fatalf("archive sha256 = %q, want %q", res.ArchiveSHA256, checksum)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	//nolint:gosec // test runs fixed git subcommands in a temporary directory.
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return string(out)
}
