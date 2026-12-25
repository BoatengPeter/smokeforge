package project

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/BoatengPeter/smokeforge/internal/patch"
)

// Drift describes one tracked file whose current content no longer matches
// project state: its hash, or the recorded value at Key.
type Drift struct {
	Path     string
	Key      string
	Expected string
	Actual   string
}

// String names the file, and the value when a single one differs.
func (d Drift) String() string {
	if d.Key == "" {
		return d.Path
	}

	return fmt.Sprintf("%s (%s: expected %s, found %s)", d.Path, d.Key, d.Expected, d.Actual)
}

// CheckDrift compares every file recorded in state against the project tree.
// Recorded paths are relative to each overlay's target directory. When several
// overlays record the same file, only the last recorded hash is compared:
// earlier hashes describe intermediate content a later overlay rewrote.
// A file that overlays only changed through recorded structured operations is
// compared by those values instead, so tools may reformat it.
// Missing files are reported with Actual "missing". Drift paths are relative
// to the project root.
func CheckDrift(root string, state *State) ([]Drift, error) {
	if state == nil {
		return nil, errors.New("check drift: state is required")
	}

	expected := make(map[string]string)
	changes := make(map[string][]patch.Change)
	hashed := make(map[string]bool)

	for _, applied := range state.Applied {
		own := make(map[string][]patch.Change)
		for _, change := range applied.Changes {
			own[change.File] = append(own[change.File], change)
		}

		for path, hash := range applied.Files {
			full, err := projectPath(applied.Target, path)
			if err != nil {
				return nil, fmt.Errorf("check drift: %w", err)
			}

			expected[full] = hash
			changes[full] = append(changes[full], own[path]...)
			hashed[full] = hashed[full] || len(own[path]) == 0
		}

		for path, hash := range applied.ProjectFiles {
			full, err := projectPath("", path)
			if err != nil {
				return nil, fmt.Errorf("check drift: %w", err)
			}

			expected[full] = hash
			hashed[full] = true
		}
	}

	maps.DeleteFunc(changes, func(path string, _ []patch.Change) bool { return hashed[path] })

	drifts, err := checkFiles(root, expected, changes)
	if err != nil {
		return nil, err
	}

	sort.Slice(drifts, func(left, right int) bool {
		return drifts[left].Path < drifts[right].Path
	})

	return drifts, nil
}

// projectPath joins an overlay target and a target-relative file path into a
// safe project-relative path. An empty target means the project root.
func projectPath(target, path string) (string, error) {
	clean, err := safeTrackedPath(path)
	if err != nil {
		return "", err
	}

	if target == "" || target == "." {
		return clean, nil
	}

	cleanTarget, err := safeTrackedPath(target)
	if err != nil {
		return "", fmt.Errorf("target: %w", err)
	}

	return safeTrackedPath(cleanTarget + "/" + clean)
}

func checkFiles(root string, files map[string]string, changes map[string][]patch.Change) ([]Drift, error) {
	drifts := make([]Drift, 0, len(files))

	for _, path := range slices.Sorted(maps.Keys(files)) {
		expected := files[path]

		clean, err := safeTrackedPath(path)
		if err != nil {
			return nil, fmt.Errorf("check drift: %w", err)
		}

		full := filepath.Join(root, filepath.FromSlash(clean))

		info, statErr := os.Stat(full)
		if errors.Is(statErr, os.ErrNotExist) {
			drifts = append(drifts, Drift{Path: clean, Expected: expected, Actual: "missing"})

			continue
		}

		if statErr != nil {
			return nil, fmt.Errorf("check drift for %q: %w", path, statErr)
		}

		if !info.Mode().IsRegular() {
			drifts = append(drifts, Drift{Path: clean, Expected: expected, Actual: "not a regular file"})

			continue
		}

		actual, err := HashFile(full)
		if err != nil {
			return nil, err
		}

		if actual == expected {
			continue
		}

		values, byValue, err := checkValues(full, clean, changes[path])
		if err != nil {
			return nil, err
		}

		if !byValue {
			values = []Drift{{Path: clean, Expected: expected, Actual: actual}}
		}

		drifts = append(drifts, values...)
	}

	return drifts, nil
}

// checkValues compares a file by its recorded values. It reports false when the
// file has to be compared as a whole: it has no values, it also holds inserted
// blocks, or it no longer parses.
func checkValues(full, path string, changes []patch.Change) ([]Drift, bool, error) {
	if len(changes) == 0 {
		return nil, false, nil
	}

	//nolint:gosec // full is a tracked path under the project root.
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, false, fmt.Errorf("check drift for %q: %w", path, err)
	}

	if bytes.Contains(data, []byte("smokeforge:begin ")) {
		return nil, false, nil
	}

	mismatches, err := patch.CheckChanges(path, data, changes)
	if err != nil {
		return nil, false, nil //nolint:nilerr // an unreadable file is drift, not a failure.
	}

	drifts := make([]Drift, 0, len(mismatches))
	for _, mismatch := range mismatches {
		drifts = append(drifts, Drift{
			Path: path, Key: mismatch.Key, Expected: mismatch.Expected, Actual: mismatch.Actual,
		})
	}

	return drifts, true, nil
}

// Rehash updates every recorded file hash from the current project tree and
// drops files that no longer exist.
func Rehash(root string, state *State) error {
	if state == nil {
		return errors.New("rehash: state is required")
	}

	for index := range state.Applied {
		applied := &state.Applied[index]

		if err := rehashFiles(root, applied.Target, applied.Files); err != nil {
			return err
		}

		if err := rehashFiles(root, "", applied.ProjectFiles); err != nil {
			return err
		}
	}

	return nil
}

func rehashFiles(root, target string, files map[string]string) error {
	for path := range files {
		clean, err := projectPath(target, path)
		if err != nil {
			return fmt.Errorf("rehash: %w", err)
		}

		full := filepath.Join(root, filepath.FromSlash(clean))

		info, statErr := os.Stat(full)
		if errors.Is(statErr, os.ErrNotExist) {
			delete(files, path)

			continue
		}

		if statErr != nil {
			return fmt.Errorf("rehash %q: %w", path, statErr)
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("rehash %q: not a regular file", path)
		}

		hash, err := HashFile(full)
		if err != nil {
			return err
		}

		files[path] = hash
	}

	return nil
}
