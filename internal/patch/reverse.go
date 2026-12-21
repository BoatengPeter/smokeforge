package patch

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
)

// ReverseChanges works out the files that result from reversing the changes of
// the removed overlays. applied holds what each overlay recorded, in application
// order, and removed the indexes to reverse. Nothing is written, so a refusal
// leaves the project as it was. A value that a remaining overlay also set stays,
// and that overlay's record in applied is updated to restore the right value.
func ReverseChanges(root string, applied [][]Change, removed []int) (map[string][]byte, error) {
	handle, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open project root: %w", err)
	}

	defer func() {
		_ = handle.Close()
	}()

	reversal := &reversal{root: handle, docs: make(map[string]document)}

	order := slices.Sorted(slices.Values(removed))
	slices.Reverse(order)

	var problems []error

	for _, index := range order {
		later := remainingChanges(applied, removed, index)

		for position := len(applied[index]) - 1; position >= 0; position-- {
			change := applied[index][position]
			if err := reversal.undo(&change, later[change.File]); err != nil {
				problems = append(problems, fmt.Errorf("%s: %s: %w", change.File, change.key(), err))
			}
		}
	}

	if len(problems) > 0 {
		return nil, fmt.Errorf("reverse recorded changes: %w", errors.Join(problems...))
	}

	return reversal.encode()
}

// remainingChanges returns the changes, by file, of the overlays that were
// applied after index and stay.
func remainingChanges(applied [][]Change, removed []int, index int) map[string][]*Change {
	remaining := make(map[string][]*Change)

	for other := index + 1; other < len(applied); other++ {
		if slices.Contains(removed, other) {
			continue
		}

		for position := range applied[other] {
			change := &applied[other][position]
			remaining[change.File] = append(remaining[change.File], change)
		}
	}

	return remaining
}

type reversal struct {
	root *os.Root
	docs map[string]document
}

func (r *reversal) encode() (map[string][]byte, error) {
	files := make(map[string][]byte, len(r.docs))

	for file, doc := range r.docs {
		if doc == nil {
			continue
		}

		data, err := doc.encode()
		if err != nil {
			return nil, fmt.Errorf("reverse recorded changes in %q: %w", file, err)
		}

		files[file] = data
	}

	return files, nil
}

// open returns nil for a file that is gone: its values went with it.
func (r *reversal) open(file string) (document, error) {
	if doc, ok := r.docs[file]; ok {
		return doc, nil
	}

	clean, err := safeRelativePath(file)
	if err != nil {
		return nil, err
	}

	data, _, err := readFile(r.root, clean)
	if errors.Is(err, os.ErrNotExist) {
		r.docs[file] = nil

		return nil, nil //nolint:nilnil // the caller has nothing to reverse.
	}

	if err != nil {
		return nil, err
	}

	doc, err := parseDocument(file, data)
	if err != nil {
		return nil, err
	}

	r.docs[file] = doc

	return doc, nil
}

func (r *reversal) undo(change *Change, later []*Change) error {
	if len(change.Path) == 0 {
		return errors.New("the record has no path")
	}

	if change.noop() {
		return nil
	}

	if handled, err := handOver(change, later); handled || err != nil {
		return err
	}

	doc, err := r.open(change.File)
	if doc == nil || err != nil {
		return err
	}

	current, err := doc.get(change.Path)
	if err != nil {
		return err
	}

	if change.Append {
		return undoAppend(doc, change, current)
	}

	return undoValue(doc, change, current, later)
}

func undoValue(doc document, change *Change, current *Value, later []*Change) error {
	if !equalValues(current, change.After) && !equalValues(current, change.Before) {
		return fmt.Errorf("expected %s, found %s; restore it or remove the feature manually",
			change.After.describe(), current.describe())
	}

	if change.Before == nil {
		if current != nil {
			if err := doc.remove(change.Path); err != nil {
				return err
			}
		}

		return pruneParents(doc, change, later)
	}

	if equalValues(current, change.Before) {
		return nil
	}

	return doc.set(change.Path, change.Before.data)
}

// handOver gives a value that a remaining overlay also set to that overlay, and
// reports whether it did.
func handOver(change *Change, later []*Change) (bool, error) {
	for _, heir := range later {
		if !related(change.Path, heir.Path) {
			continue
		}

		samePath := len(change.Path) == len(heir.Path)

		switch {
		case samePath && change.Append && heir.Append:
			if !heir.noop() || !equalValues(change.After, heir.After) {
				continue
			}

			heir.Before = nil
		case samePath && change.Append:
			if list, ok := listOf(heir.Before); ok {
				heir.Before = &Value{data: withoutLast(list, change.After.data)}
			}
		case samePath && !heir.Append:
			heir.Before = change.Before
			heir.Parents = max(heir.Parents, change.Parents)
		default:
			return false, fmt.Errorf("a feature that stays changed %s after this one; remove both", heir.key())
		}

		return true, nil
	}

	return false, nil
}

func undoAppend(doc document, change *Change, current *Value) error {
	if current == nil {
		return nil
	}

	list, ok := listOf(current)
	if !ok {
		return fmt.Errorf("expected a list, found %s; restore it or remove the feature manually", current.describe())
	}

	shorter := withoutLast(list, change.After.data)
	if len(shorter) == len(list) {
		return nil
	}

	return doc.set(change.Path, shorter)
}

func withoutLast(list []any, element any) []any {
	for index := len(list) - 1; index >= 0; index-- {
		if reflect.DeepEqual(list[index], element) {
			return slices.Delete(slices.Clone(list), index, index+1)
		}
	}

	return list
}

// pruneParents deletes the objects that the change created and that are empty
// now. One that is still in use passes to the remaining overlays inside it.
func pruneParents(doc document, change *Change, later []*Change) error {
	for count := range change.Parents {
		parent := change.Path[:len(change.Path)-1-count]
		if len(parent) == 0 {
			return nil
		}

		value, err := doc.get(parent)
		if err != nil {
			return err
		}

		if value == nil {
			continue
		}

		if mapping, ok := mapOf(value); ok && len(mapping) == 0 {
			if err := doc.remove(parent); err != nil {
				return err
			}

			continue
		}

		top := len(change.Path) - change.Parents
		for _, heir := range later {
			if len(heir.Path) > top && related(change.Path[:top], heir.Path) {
				heir.Parents = max(heir.Parents, len(heir.Path)-top)
			}
		}

		return nil
	}

	return nil
}
