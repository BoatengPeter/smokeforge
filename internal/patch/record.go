package patch

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// edit describes one structured operation to record.
type edit struct {
	file string
	path []string
	// value is what the operation wrote at path; nil for a deletion.
	value *Value
	// appended marks value as a new list element.
	appended bool
	// whole records the value as one, not key by key.
	whole bool
}

// record compares a file before and after an edit. It returns one change per
// value that the edit wrote or removed.
func (e *edit) record(before, after []byte) ([]Change, error) {
	changes, err := e.compare(before, after)
	if err != nil {
		return nil, err
	}

	for index := range changes {
		change := &changes[index]
		if err := errors.Join(change.Before.checkRecordable(), change.After.checkRecordable()); err != nil {
			return nil, fmt.Errorf("record %q: %w", change.key(), err)
		}
	}

	return changes, nil
}

func (e *edit) compare(before, after []byte) ([]Change, error) {
	oldDoc, err := parseDocument(e.file, before)
	if err != nil {
		return nil, err
	}

	newDoc, err := parseDocument(e.file, after)
	if err != nil {
		return nil, err
	}

	oldValue, err := oldDoc.get(e.path)
	if err != nil {
		return nil, fmt.Errorf("record %q: %w", strings.Join(e.path, "."), err)
	}

	if e.appended {
		change := Change{File: e.file, Path: e.path, Append: true, After: e.value}

		oldList, _ := listOf(oldValue)

		newValue, err := newDoc.get(e.path)
		if err != nil {
			return nil, err
		}

		// Adding a Python dependency that is already there appends nothing.
		if newList, _ := listOf(newValue); len(newList) == len(oldList) {
			change.Before = e.value
		}

		return []Change{change}, nil
	}

	newValue, err := newDoc.get(e.path)
	if err != nil {
		return nil, fmt.Errorf("record %q: %w", strings.Join(e.path, "."), err)
	}

	parents, err := missingParents(oldDoc, e.path)
	if err != nil {
		return nil, err
	}

	return e.leaves(e.path, oldValue, newValue, e.value, parents), nil
}

func (e *edit) leaves(at []string, before, after, wrote *Value, parents int) []Change {
	oldMap, oldIsMap := mapOf(before)
	newMap, newIsMap := mapOf(after)

	if !e.whole && newIsMap && (before == nil || oldIsMap) && len(oldMap)+len(newMap) > 0 {
		if before == nil {
			parents++
		}

		keys := slices.AppendSeq(slices.Collect(maps.Keys(oldMap)), maps.Keys(newMap))
		slices.Sort(keys)

		wroteMap, _ := mapOf(wrote)
		changes := make([]Change, 0, len(keys))

		for _, key := range slices.Compact(keys) {
			child := append(slices.Clone(at), key)
			changes = append(changes, e.leaves(
				child, entry(oldMap, key), entry(newMap, key), entry(wroteMap, key), parents,
			)...)
		}

		return changes
	}

	if equalValues(before, after) && wrote == nil {
		return nil
	}

	return []Change{{File: e.file, Path: at, Parents: parents, Before: before, After: after}}
}

func missingParents(doc document, at []string) (int, error) {
	missing := 0

	for length := len(at) - 1; length > 0; length-- {
		value, err := doc.get(at[:length])
		if err != nil {
			return 0, err
		}

		if value != nil {
			break
		}

		missing++
	}

	return missing, nil
}

func mapOf(value *Value) (map[string]any, bool) {
	if value == nil {
		return nil, false
	}

	mapping, ok := value.data.(map[string]any)

	return mapping, ok
}

func entry(mapping map[string]any, key string) *Value {
	value, ok := mapping[key]
	if !ok {
		return nil
	}

	return &Value{data: value}
}

func documentEdit(file, operation, pathValue string, value any) (*edit, error) {
	segments, err := splitPath(pathValue)
	if err != nil {
		return nil, err
	}

	out := &edit{file: file, path: segments, appended: operation == opAppend}

	if operation != opDelete {
		out.value = newValue(value)
	}

	return out, nil
}

func dependencyEdit(file string, dependency *Dependency) *edit {
	out := &edit{file: file, value: &Value{data: dependency.Version}, whole: true}

	switch strings.ToLower(path.Base(file)) {
	case "go.mod":
		out.path = []string{dependency.Module}
	case "pyproject.toml":
		out.path = []string{"project", "dependencies"}
		out.value = &Value{data: pythonRequirement(dependency.Module, dependency.Version)}
		out.appended = true
	default:
		out.path = []string{"dependencies", dependency.Module}
	}

	return out
}
