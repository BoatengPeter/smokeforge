package manifest

import (
	"slices"
	"strings"
	"testing"
)

func stackRequiresManifest() *Manifest {
	m := variantManifest()
	m.Features = append(m.Features,
		Feature{
			ID:    "testing",
			Name:  "Testing",
			Kinds: []string{"frontend"},
			Variants: []Variant{{
				ID:       "e2e",
				Name:     "E2E",
				Default:  true,
				Overlays: map[string]string{"next": "overlays/next/testing/e2e"},
			}},
		},
		Feature{
			ID:    "ci",
			Name:  "CI",
			Kinds: []string{"backend", "frontend"},
			Variants: []Variant{{
				ID:      "github",
				Name:    "GitHub",
				Default: true,
				Overlays: map[string]string{
					"go/chi": "overlays/go/ci",
					"next":   "overlays/next/ci",
				},
				StackRequires: map[string][]string{"next": {"testing:e2e"}},
			}},
		},
		Feature{
			ID:            "docker",
			Name:          "Docker",
			Kinds:         []string{"backend", "frontend"},
			Overlays:      map[string]string{"go/chi": "overlays/go/docker", "next": "overlays/next/docker"},
			StackRequires: map[string][]string{"next": {"testing"}},
		},
	)

	return m
}

func TestStackRequiresValid(t *testing.T) {
	t.Parallel()

	if err := stackRequiresManifest().Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestStackRequiresParses(t *testing.T) {
	t.Parallel()

	m, err := Parse([]byte(`schemaVersion: 1
name: parse
kinds: {backend: {max: 1}}
stacks: []
features:
  - id: ci
    name: CI
    kinds: [backend]
    stackRequires: {go/chi: [testing]}
    variants:
      - id: github
        name: GitHub
        stackRequires:
          next: [testing:e2e]
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if got := m.Features[0].Variants[0].StackRequires["next"]; !slices.Equal(got, []string{"testing:e2e"}) {
		t.Fatalf("variant stackRequires = %v", got)
	}

	if got := m.Features[0].StackRequires["go/chi"]; !slices.Equal(got, []string{"testing"}) {
		t.Fatalf("feature stackRequires = %v", got)
	}
}

func TestRequiresFor(t *testing.T) {
	t.Parallel()

	m := stackRequiresManifest()
	ci := m.Features[len(m.Features)-2]
	docker := m.Features[len(m.Features)-1]

	tests := []struct {
		name    string
		feature Feature
		variant string
		stack   string
		want    []string
	}{
		{name: "variant requirement on its stack", feature: ci, variant: "github", stack: "next", want: []string{"testing:e2e"}},
		{name: "variant requirement on other stack", feature: ci, variant: "github", stack: "go/chi", want: nil},
		{name: "feature requirement on its stack", feature: docker, stack: "next", want: []string{"testing"}},
		{name: "feature requirement on other stack", feature: docker, stack: "go/chi", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.feature.RequiresFor(tt.variant, tt.stack); !slices.Equal(got, tt.want) {
				t.Fatalf("RequiresFor = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStackRequiresRejectsInvalid(t *testing.T) {
	t.Parallel()

	ciIndex := func(m *Manifest) *Variant { return &m.Features[len(m.Features)-2].Variants[0] }

	cases := []struct {
		name   string
		mutate func(*Manifest)
		want   string
	}{
		{
			name:   "stack without overlay",
			mutate: func(m *Manifest) { ciIndex(m).StackRequires = map[string][]string{"nope": {"testing"}} },
			want:   "no overlay for stack",
		},
		{
			name:   "unknown required feature",
			mutate: func(m *Manifest) { ciIndex(m).StackRequires = map[string][]string{"next": {"nope"}} },
			want:   "unknown feature",
		},
		{
			name:   "required feature unavailable on stack",
			mutate: func(m *Manifest) { ciIndex(m).StackRequires = map[string][]string{"go/chi": {"testing:e2e"}} },
			want:   "not available on stack",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := stackRequiresManifest()
			tt.mutate(m)

			err := m.Validate()
			if err == nil {
				t.Fatal("expected error")
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}
