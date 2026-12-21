package patch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Change records what an overlay did to one value of a structured file, so that
// removal can reverse it.
type Change struct {
	File string   `json:"file"`
	Path []string `json:"path"`
	// Append marks After as an element added to the list at Path.
	Append bool `json:"append,omitempty"`
	// Parents counts the objects above Path that the change had to create.
	Parents int `json:"parents,omitempty"`
	// Before is nil when the value did not exist, and After when it was deleted.
	// They are equal when the overlay found its value already there.
	Before *Value `json:"before"`
	After  *Value `json:"after"`
}

// Value is one recorded value. It keeps an explicit null apart from an absent
// key, and a whole-number float apart from an integer.
type Value struct {
	data any
}

// MarshalJSON writes the value as {"value": ...}.
func (v Value) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"value": encodable(v.data)})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (v *Value) UnmarshalJSON(data []byte) error {
	var wrapper struct {
		Value any `json:"value"`
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	if err := decoder.Decode(&wrapper); err != nil {
		return fmt.Errorf("parse recorded value: %w", err)
	}

	v.data = normalize(wrapper.Value)

	return nil
}

// maxValueText keeps a large value from flooding an error message.
const maxValueText = 80

// describe formats a value for people. A nil value is an absent key.
func (v *Value) describe() string {
	if v == nil {
		return "nothing"
	}

	if replaced, ok := v.data.(blocked); ok {
		return replaced.parent + " replaced by another value"
	}

	text, err := json.Marshal(encodable(v.data))
	if err != nil {
		return fmt.Sprintf("%v", v.data)
	}

	if len(text) > maxValueText {
		return strings.ToValidUTF8(string(text[:maxValueText]), "") + "…"
	}

	return string(text)
}

// blocked stands in for a value that cannot exist, because something above it is
// no longer an object. It never equals a recorded value.
type blocked struct {
	parent string
}

func (c *Change) key() string {
	return strings.Join(c.Path, ".")
}

// noop reports whether the overlay found its value already there.
func (c *Change) noop() bool {
	return c.Before != nil && equalValues(c.Before, c.After)
}

func equalValues(left, right *Value) bool {
	if left == nil || right == nil {
		return left == right
	}

	return reflect.DeepEqual(left.data, right.data)
}

// unrecordable holds a value that JSON cannot represent, such as a TOML date. It
// may sit beside a recorded value, but cannot be part of one.
type unrecordable struct {
	value any
}

// normalize converts a decoded value to the types that every format shares, so
// that values from different parsers compare equal.
func normalize(value any) any {
	switch typed := value.(type) {
	case nil, bool, string, int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return unrecordable{value: typed}
		}

		return typed
	case json.Number:
		if integer, err := typed.Int64(); err == nil {
			return integer
		}

		if float, err := typed.Float64(); err == nil {
			return float
		}

		return unrecordable{value: typed}
	case []any:
		return convertList(typed, normalize)
	case map[string]any:
		return convertMap(typed, normalize)
	default:
		return unrecordable{value: value}
	}
}

// encodable is the inverse of normalize for JSON: a whole-number float keeps its
// decimal point, so it does not come back as an integer.
func encodable(value any) any {
	switch typed := value.(type) {
	case float64:
		text := strconv.FormatFloat(typed, 'g', -1, 64)
		if !strings.ContainsAny(text, ".e") {
			text += ".0"
		}

		return json.Number(text)
	case []any:
		return convertList(typed, encodable)
	case map[string]any:
		return convertMap(typed, encodable)
	case unrecordable:
		return fmt.Sprint(typed.value)
	default:
		return value
	}
}

func convertList(list []any, convert func(any) any) []any {
	out := make([]any, 0, len(list))
	for _, item := range list {
		out = append(out, convert(item))
	}

	return out
}

func convertMap(mapping map[string]any, convert func(any) any) map[string]any {
	out := make(map[string]any, len(mapping))
	for key, item := range mapping {
		out[key] = convert(item)
	}

	return out
}

// checkRecordable rejects a value that would not survive being recorded.
func (v *Value) checkRecordable() error {
	if v == nil {
		return nil
	}

	return checkRecordable(v.data)
}

func checkRecordable(value any) error {
	switch typed := value.(type) {
	case unrecordable:
		return fmt.Errorf("the value %v (%T) cannot be recorded for removal", typed.value, typed.value)
	case []any:
		for _, item := range typed {
			if err := checkRecordable(item); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, item := range typed {
			if err := checkRecordable(item); err != nil {
				return err
			}
		}
	}

	return nil
}

// Mismatch is a recorded value that was changed since.
type Mismatch struct {
	Key      string
	Expected string
	Actual   string
}

// CheckChanges compares a file with the changes that overlays recorded for it,
// in application order. A value matches when it is as the overlay left it, or
// back to what it was before.
func CheckChanges(file string, data []byte, changes []Change) ([]Mismatch, error) {
	doc, err := parseDocument(file, data)
	if err != nil {
		return nil, err
	}

	var mismatches []Mismatch

	for index := range changes {
		change := &changes[index]
		if change.noop() || slices.ContainsFunc(changes[index+1:], func(later Change) bool {
			return !later.noop() && related(change.Path, later.Path)
		}) {
			continue
		}

		current, err := doc.get(change.Path)
		if err != nil {
			return nil, err
		}

		if change.Append {
			if _, isList := listOf(current); current == nil || isList {
				continue
			}
		} else if equalValues(current, change.After) || equalValues(current, change.Before) {
			continue
		}

		mismatches = append(mismatches, Mismatch{
			Key: change.key(), Expected: change.After.describe(), Actual: current.describe(),
		})
	}

	return mismatches, nil
}

// related reports whether one path is the other or lies beneath it.
func related(left, right []string) bool {
	shortest := min(len(left), len(right))

	return slices.Equal(left[:shortest], right[:shortest])
}

func listOf(value *Value) ([]any, bool) {
	if value == nil {
		return nil, false
	}

	list, ok := value.data.([]any)

	return list, ok
}
