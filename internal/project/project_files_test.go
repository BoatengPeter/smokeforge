package project

import (
	"testing"
)

func TestProjectFilesResolveAgainstProjectRoot(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeDriftFile(t, root, "DEPLOYMENT.md", "root")
	writeDriftFile(t, root, "apps/api/DEPLOYMENT.md", "app")

	state := &State{
		SchemaVersion: 1, Name: "app", Kind: "fullstack",
		Targets: []Target{{Path: "apps/api", Stack: "go"}},
		Applied: []AppliedOverlay{{
			Overlay: "docker", Target: "apps/api",
			Files:        map[string]string{"DEPLOYMENT.md": HashBytes([]byte("app"))},
			ProjectFiles: map[string]string{"DEPLOYMENT.md": "stale", "gone.md": "stale"},
		}},
	}

	if err := Rehash(root, state); err != nil {
		t.Fatalf("rehash: %v", err)
	}

	files := state.Applied[0].ProjectFiles
	if len(files) != 1 || files["DEPLOYMENT.md"] != HashBytes([]byte("root")) {
		t.Fatalf("project files = %v", files)
	}

	lock := &Lock{LockVersion: 1, Registry: RegistryLock{Tag: "v1.0.0"}}
	if err := WriteState(root, state, lock); err != nil {
		t.Fatalf("write state: %v", err)
	}

	// Older versions read up to 2, so they ask for an update instead of failing on the field.
	loaded, err := LoadState(root)
	if err != nil {
		t.Fatalf("load state: %v", err)
	}

	if loaded.SchemaVersion != 3 || len(loaded.Applied[0].ProjectFiles) != 1 {
		t.Fatalf("loaded = %+v", loaded)
	}

	drifts, err := CheckDrift(root, loaded)
	if err != nil || len(drifts) != 0 {
		t.Fatalf("drift = %v, %v", drifts, err)
	}
}
