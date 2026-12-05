package engine

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/project"
)

func TestGenerateRecordsRegistryPin(t *testing.T) {
	t.Parallel()

	reg, _ := fixture(t)
	reg.Source = "https://example.com/releases"
	reg.Tag = "v1.2.3"
	reg.Commit = "0123456789abcdef0123456789abcdef01234567"
	reg.ArchiveSHA256 = strings.Repeat("a", 64)

	target := filepath.Join(t.TempDir(), "acme")
	if _, err := Generate(t.Context(), Request{
		Registry: &reg,
		Plan:     fixturePlan(t, reg),
		Target:   target,
		NoGit:    true,
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	lock, err := project.LoadLock(target)
	if err != nil {
		t.Fatalf("load lock: %v", err)
	}

	want := project.RegistryLock{
		Source:        reg.Source,
		Tag:           reg.Tag,
		Commit:        reg.Commit,
		ArchiveSHA256: reg.ArchiveSHA256,
	}
	if lock.Registry != want {
		t.Fatalf("lock registry = %+v, want %+v", lock.Registry, want)
	}

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatalf("load state: %v", err)
	}

	if state.Registry.Tag != reg.Tag || state.Registry.Commit != reg.Commit {
		t.Fatalf("state registry = %+v", state.Registry)
	}
}

func TestValidateRegistryTag(t *testing.T) {
	t.Parallel()

	reg, _ := fixture(t)
	reg.Tag = "v1.2.3"

	tests := []struct {
		name    string
		locked  string
		wantErr bool
	}{
		{name: "same tag", locked: "v1.2.3"},
		{name: "legacy unresolved latest lock", locked: "latest"},
		{name: "different tag", locked: "v1.0.0", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lock := &project.Lock{LockVersion: 1, Registry: project.RegistryLock{Tag: tt.locked}}

			err := validateRegistry(&reg, lock)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateRegistryArchiveChecksum(t *testing.T) {
	t.Parallel()

	reg, _ := fixture(t)
	reg.Tag = "v1.2.3"
	reg.ArchiveSHA256 = strings.Repeat("a", 64)

	tests := []struct {
		name    string
		locked  string
		wantErr bool
	}{
		{name: "matching checksum", locked: strings.Repeat("a", 64)},
		{name: "unrecorded checksum", locked: ""},
		{name: "republished release", locked: strings.Repeat("b", 64), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lock := &project.Lock{
				LockVersion: 1,
				Registry:    project.RegistryLock{Tag: "v1.2.3", ArchiveSHA256: tt.locked},
			}

			err := validateRegistry(&reg, lock)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
