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
// project state: its hash, or the recorded value or Markdown block at Key.
type Drift struct {
	Path     string
	Key      string
	Expected string
	Actual   string
}

// String names the file, and the value or block when a single one differs.
func (d Drift) String() string {
	if d.Key == "" {
		return d.Path
	}

	return fmt.Sprintf("%s (%s: expected %s, found %s)", d.Path, d.Key, d.Expected, d.Actual)
}

// tracked is what the overlays recorded about one file.
type tracked struct {
	hash    string
	changes []patch.Change
	blocks  []patch.Block
	// byValue and byBlock report that every overlay which records the file made
	// only structured changes to it, or only inserts into Markdown.
	byValue, byBlock bool
}

// CheckDrift compares every file recorded in state against the project tree.
// Recorded paths are relative to each overlay's target directory. When several
// overlays record the same file, only the last recorded hash is compared:
// earlier hashes describe intermediate content a later overlay rewrote.
// A file that overlays only changed through recorded structured operations is
// compared by those values instead, so tools may reformat it. A Markdown file that
// overlays only inserted into is compared by those inserts.
// Missing files are reported with Actual "missing". Drift paths are relative
// to the project root.
func CheckDrift(root string, state *State) ([]Drift, error) {
	if state == nil {
		return nil, errors.New("check drift: state is required")
	}

	files := make(map[string]*tracked)

	for index := range state.Applied {
		if err := track(files, &state.Applied[index]); err != nil {
			return nil, fmt.Errorf("check drift: %w", err)
		}
	}

	drifts, err := checkFiles(root, files)
	if err != nil {
		return nil, err
	}

	sort.SliceStable(drifts, func(left, right int) bool {
		return drifts[left].Path < drifts[right].Path
	})

	return drifts, nil
}

func track(files map[string]*tracked, applied *AppliedOverlay) error {
	changes := make(map[string][]patch.Change)
	for _, change := range applied.Changes {
		changes[change.File] = append(changes[change.File], change)
	}

	for path, hash := range applied.Files {
		full, err := projectPath(applied.Target, path)
		if err != nil {
			return err
		}

		trackFile(files, full, hash, changes[path], blocksIn(applied.Blocks, path, false))
	}

	for path, hash := range applied.ProjectFiles {
		full, err := projectPath("", path)
		if err != nil {
			return err
		}

		trackFile(files, full, hash, nil, blocksIn(applied.Blocks, path, true))
	}

	return nil
}

func trackFile(files map[string]*tracked, full, hash string, changes []patch.Change, blocks []patch.Block) {
	file := files[full]
	if file == nil {
		file = &tracked{byValue: true, byBlock: true}
		files[full] = file
	}

	file.hash = hash
	file.changes = append(file.changes, changes...)
	file.blocks = append(file.blocks, blocks...)
	file.byValue = file.byValue && len(changes) > 0
	file.byBlock = file.byBlock && len(blocks) > 0 && len(changes) == 0
}

func blocksIn(blocks []patch.Block, file string, inProject bool) []patch.Block {
	found := make([]patch.Block, 0, len(blocks))

	for _, block := range blocks {
		if block.File == file && block.Project == inProject {
			found = append(found, block)
		}
	}

	return found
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

func checkFiles(root string, files map[string]*tracked) ([]Drift, error) {
	drifts := make([]Drift, 0, len(files))

	for _, path := range slices.Sorted(maps.Keys(files)) {
		expected := files[path].hash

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

		parts, inParts, err := files[path].check(full, clean)
		if err != nil {
			return nil, err
		}

		if !inParts {
			parts = []Drift{{Path: clean, Expected: expected, Actual: actual}}
		}

		drifts = append(drifts, parts...)
	}

	return drifts, nil
}

// check compares a file by its recorded parts. It reports false when the file has
// to be compared as a whole.
func (f *tracked) check(full, path string) ([]Drift, bool, error) {
	switch {
	case f.byBlock:
		drifts, err := checkBlocks(full, path, f.blocks)

		return drifts, true, err
	case f.byValue:
		return checkValues(full, path, f.changes)
	default:
		return nil, false, nil
	}
}

func checkBlocks(full, path string, blocks []patch.Block) ([]Drift, error) {
	//nolint:gosec // full is a tracked path under the project root.
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("check drift for %q: %w", path, err)
	}

	drifts := make([]Drift, 0, len(blocks))

	for _, block := range blocks {
		digest, err := block.Digest(string(data))
		if err == nil && digest == block.Hash {
			continue
		}

		actual := "changed text"

		switch {
		case err != nil:
			actual = "damaged markers"
		case digest == "":
			actual = "missing"
		}

		drifts = append(drifts, Drift{Path: path, Key: block.Marker, Expected: "the generated text", Actual: actual})
	}

	return drifts, nil
}

// checkValues compares a file by its recorded values. It reports false when the
// file has to be compared as a whole: it also holds inserted blocks, or it no
// longer parses.
func checkValues(full, path string, changes []patch.Change) ([]Drift, bool, error) {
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

		if err := HashBlocks(root, applied.Target, applied.Blocks); err != nil {
			return err
		}
	}

	return nil
}

// HashBlocks sets the hash of every block from the current project tree. A block
// with damaged markers, or in a missing file, keeps the hash it has.
func HashBlocks(root, target string, blocks []patch.Block) error {
	for index := range blocks {
		block := &blocks[index]

		base := target
		if block.Project {
			base = ""
		}

		clean, err := projectPath(base, block.File)
		if err != nil {
			return fmt.Errorf("hash block %q: %w", block.Marker, err)
		}

		//nolint:gosec // clean is a safe path under the project root.
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(clean)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("hash block %q: %w", block.Marker, err)
		}

		if digest, err := block.Digest(string(data)); err == nil {
			block.Hash = digest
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
