// Package manifest defines the smokeforge template registry schema and its
// validation rules.
package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"gopkg.in/yaml.v3"
)

// Manifest describes a template registry: its stack catalog, feature catalog,
// and per-kind selection limits.
type Manifest struct {
	SchemaVersion int `yaml:"schemaVersion"`
	// MinCLIVersion is the oldest smokeforge release that can load this
	// registry. See CheckCompatibility.
	MinCLIVersion string          `yaml:"minCliVersion"`
	Name          string          `yaml:"name"`
	Kinds         map[string]Kind `yaml:"kinds"`
	Stacks        []Stack         `yaml:"stacks"`
	Features      []Feature       `yaml:"features"`
	Presets       []Preset        `yaml:"presets"`
}

// Preset is a named feature bundle used as a starting selection.
type Preset struct {
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Kinds       []string `yaml:"kinds"`
	Stacks      []string `yaml:"stacks"`
	Default     bool     `yaml:"default"`
	Features    []string `yaml:"features"`
}

// AppliesToKind reports whether the preset is available for kind. A preset
// without kinds applies to every kind.
func (p Preset) AppliesToKind(kind string) bool {
	if len(p.Kinds) == 0 {
		return true
	}

	return slices.Contains(p.Kinds, kind)
}

// DefaultPresetForKind returns the default preset for kind, if any.
func (m *Manifest) DefaultPresetForKind(kind string) *Preset {
	for index := range m.Presets {
		if m.Presets[index].Default && m.Presets[index].AppliesToKind(kind) {
			return &m.Presets[index]
		}
	}

	return nil
}

// FindPreset returns the preset with the given ID, if any.
func (m *Manifest) FindPreset(id string) *Preset {
	for index := range m.Presets {
		if m.Presets[index].ID == id {
			return &m.Presets[index]
		}
	}

	return nil
}

// Kind declares how many targets of a kind a project may select.
type Kind struct {
	Max int `yaml:"max"`
}

// Stack identifies a base template and the variables it requires.
type Stack struct {
	ID        string   `yaml:"id"`
	Kind      string   `yaml:"kind"`
	Name      string   `yaml:"name"`
	Template  string   `yaml:"template"`
	Variables []string `yaml:"variables"`
}

// Feature declares a composable capability, its variants, and its dependency
// and conflict rules.
type Feature struct {
	ID       string    `yaml:"id"`
	Name     string    `yaml:"name"`
	Kinds    []string  `yaml:"kinds"`
	Stacks   []string  `yaml:"stacks"`
	Variants []Variant `yaml:"variants"`
	Requires []string  `yaml:"requires"`
	// StackRequires adds requirements that apply only when the feature is
	// applied to the keyed stack.
	StackRequires map[string][]string `yaml:"stackRequires"`
	Conflicts     []string            `yaml:"conflicts"`
	Overlays      map[string]string   `yaml:"overlays"`
}

// RequiresFor returns the feature's requirements on stackID, including those
// of variantID when it names one of the feature's variants.
func (f Feature) RequiresFor(variantID, stackID string) []string {
	var refs []string

	refs = append(refs, f.Requires...)
	refs = append(refs, f.StackRequires[stackID]...)

	for _, variant := range f.Variants {
		if variantID != "" && variant.ID == variantID {
			refs = append(refs, variant.Requires...)
			refs = append(refs, variant.StackRequires[stackID]...)

			break
		}
	}

	return refs
}

// Variant selects an implementation of a feature.
type Variant struct {
	ID       string   `yaml:"id"`
	Name     string   `yaml:"name"`
	Default  bool     `yaml:"default"`
	Stacks   []string `yaml:"stacks"`
	Requires []string `yaml:"requires"`
	// StackRequires adds requirements that apply only when the variant is
	// applied to the keyed stack.
	StackRequires map[string][]string `yaml:"stackRequires"`
	Conflicts     []string            `yaml:"conflicts"`
	Overlays      map[string]string   `yaml:"overlays"`
}

// Parse decodes a single YAML manifest document and rejects unknown fields.
func Parse(data []byte) (*Manifest, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}

	var extra any

	err := dec.Decode(&extra)
	switch {
	case err == nil:
		return nil, errors.New("parse manifest: multiple YAML documents are not supported")
	case errors.Is(err, io.EOF):
		return &m, nil
	default:
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
}

// LoadFile reads and parses a manifest from path.
func LoadFile(path string) (*Manifest, error) {
	//nolint:gosec // path is chosen by the CLI or resolved from a verified cache entry.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest %q: %w", path, err)
	}

	return Parse(data)
}
