package patch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"
)

// document gives every structured format the same operations by path. A path is
// never empty.
type document interface {
	// get returns nil when there is no value at the path.
	get(path []string) (*Value, error)
	set(path []string, value any) error
	remove(path []string) error
	encode() ([]byte, error)
	// plain returns the whole document as decoded data.
	plain() any
}

// parseDocument picks the format from the file name.
func parseDocument(file string, data []byte) (document, error) {
	base := strings.ToLower(path.Base(file))

	switch {
	case base == "go.mod":
		parsed, err := modfile.Parse(base, data, nil)
		if err != nil {
			return nil, fmt.Errorf("parse go.mod: %w", err)
		}

		return &goModDocument{file: parsed}, nil
	case strings.HasSuffix(base, ".yaml"), strings.HasSuffix(base, ".yml"):
		return parseYAMLDocument(data)
	case strings.HasSuffix(base, ".toml"):
		var root map[string]any
		if err := toml.Unmarshal(data, &root); err != nil {
			return nil, fmt.Errorf("parse toml: %w", err)
		}

		return &treeDocument{root: root, marshal: toml.Marshal}, nil
	default:
		var root any

		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()

		if err := decoder.Decode(&root); err != nil {
			return nil, fmt.Errorf("parse json: %w", err)
		}

		return &treeDocument{root: root, marshal: marshalJSON}, nil
	}
}

func marshalJSON(value any) ([]byte, error) {
	var buf bytes.Buffer

	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(value); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// treeDocument is a JSON or TOML document.
type treeDocument struct {
	root    any
	marshal func(any) ([]byte, error)
}

func (d *treeDocument) plain() any { return d.root }

func (d *treeDocument) get(path []string) (*Value, error) {
	current := d.root

	for index, segment := range path {
		mapping, ok := current.(map[string]any)
		if !ok {
			return &Value{data: blocked{parent: strings.Join(path[:index], ".")}}, nil
		}

		if current, ok = mapping[segment]; !ok {
			return nil, nil //nolint:nilnil // an absent key is not an error.
		}
	}

	return newValue(current), nil
}

func (d *treeDocument) set(path []string, value any) error {
	updated, err := setTree(d.root, path, value)
	if err != nil {
		return err
	}

	d.root = updated

	return nil
}

func (d *treeDocument) remove(path []string) error {
	_, err := deleteTree(d.root, path)

	return err
}

func (d *treeDocument) encode() ([]byte, error) {
	out, err := d.marshal(d.root)
	if err != nil {
		return nil, fmt.Errorf("encode document: %w", err)
	}

	return out, nil
}

// yamlDocument works on nodes, which keep comments and key order.
type yamlDocument struct {
	document yaml.Node
}

func parseYAMLDocument(data []byte) (*yamlDocument, error) {
	var doc yamlDocument
	if err := yaml.Unmarshal(data, &doc.document); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}

	if len(doc.document.Content) == 0 {
		return nil, errors.New("parse yaml: empty document")
	}

	return &doc, nil
}

func (d *yamlDocument) plain() any {
	var out any
	if err := d.document.Decode(&out); err != nil {
		return err
	}

	return out
}

func (d *yamlDocument) get(path []string) (*Value, error) {
	current := d.document.Content[0]

	for index, segment := range path {
		if current.Kind != yaml.MappingNode {
			return &Value{data: blocked{parent: strings.Join(path[:index], ".")}}, nil
		}

		position := yamlFind(current, segment)
		if position < 0 {
			return nil, nil //nolint:nilnil // an absent key is not an error.
		}

		current = current.Content[position+1]
	}

	var decoded any
	if err := current.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode yaml value: %w", err)
	}

	return newValue(decoded), nil
}

func (d *yamlDocument) set(path []string, value any) error {
	return yamlSet(d.document.Content[0], path, value)
}

func (d *yamlDocument) remove(path []string) error {
	return yamlDelete(d.document.Content[0], path)
}

func (d *yamlDocument) encode() ([]byte, error) {
	return encodeYAML(&d.document)
}

// goModDocument exposes the requirements of a go.mod file by module path.
type goModDocument struct {
	file *modfile.File
}

func (d *goModDocument) plain() any {
	out := make(map[string]any, len(d.file.Require))
	for _, requirement := range d.file.Require {
		out[requirement.Mod.Path] = requirement.Mod.Version
	}

	return out
}

func (d *goModDocument) get(path []string) (*Value, error) {
	for _, requirement := range d.file.Require {
		if len(path) == 1 && requirement.Mod.Path == path[0] {
			return &Value{data: requirement.Mod.Version}, nil
		}
	}

	return nil, nil //nolint:nilnil // an absent module is not an error.
}

func (d *goModDocument) set(path []string, value any) error {
	version, ok := value.(string)
	if !ok || len(path) != 1 {
		return fmt.Errorf("go.mod requirement %q: invalid recorded version", strings.Join(path, "."))
	}

	if err := d.file.AddRequire(path[0], version); err != nil {
		return fmt.Errorf("set go.mod requirement: %w", err)
	}

	return nil
}

func (d *goModDocument) remove(path []string) error {
	if err := d.file.DropRequire(strings.Join(path, ".")); err != nil {
		return fmt.Errorf("drop go.mod requirement: %w", err)
	}

	return nil
}

func (d *goModDocument) encode() ([]byte, error) {
	d.file.Cleanup()

	out, err := d.file.Format()
	if err != nil {
		return nil, fmt.Errorf("format go.mod: %w", err)
	}

	return out, nil
}

func newValue(data any) *Value {
	return &Value{data: normalize(data)}
}
