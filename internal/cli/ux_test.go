package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	cmd := newRootCmd(&out, &out, "dev")
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(t.Context())

	return out.String(), err
}

func TestNewRejectsUsedDirectoryBeforeLoadingTheRegistry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := runCommand(t, "new", dir, "--registry", filepath.Join(dir, "missing"), "--no-input")
	if err == nil || !strings.Contains(err.Error(), "choose another directory") {
		t.Fatalf("error = %v", err)
	}
}

func TestDoctorProjectDir(t *testing.T) {
	t.Parallel()

	_, err := runCommand(t, "doctor", "--registry", "../../testdata/registry", "--cache-dir", t.TempDir(), "--project-dir", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "project") {
		t.Fatalf("error = %v, want the requested project to be checked", err)
	}
}

func TestNewFlagMistakes(t *testing.T) {
	t.Parallel()

	registryDir := writeGenerationRegistry(t)

	_, err := runCommand(t, "new", filepath.Join(t.TempDir(), "app"), "--registry", registryDir, "--preset", "fulstack", "--no-input")
	if err == nil || !strings.Contains(err.Error(), `unknown preset "fulstack"`) || !strings.Contains(err.Error(), "logging-only") {
		t.Fatalf("error = %v, want the typo and the available presets", err)
	}

	out, err := runCommand(t, "new", filepath.Join(t.TempDir(), "app"), "--registry", registryDir, "--stack", "test/plain", "--no-input", "--dry-run")
	if err != nil {
		t.Fatalf("a stack belongs to one kind, so --kind is not needed: %v\n%s", err, out)
	}
}
