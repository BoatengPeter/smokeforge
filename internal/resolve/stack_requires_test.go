package resolve

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
)

func stackRequiresRegistry(t *testing.T) (string, *manifest.Manifest) {
	t.Helper()

	dir, m := variantRegistry(t)

	for _, overlay := range []string{"overlays/go/ci", "overlays/next/ci"} {
		writeFile(t, filepath.Join(dir, overlay, "overlay.yaml"),
			"id: ci\nops:\n  - env:\n      key: CI_FLAG\n      example: \"1\"\n")
	}

	m.Features = append(m.Features, manifest.Feature{
		ID:    "ci",
		Name:  "CI",
		Kinds: []string{"backend", "frontend"},
		Variants: []manifest.Variant{{
			ID:      "github",
			Default: true,
			Overlays: map[string]string{
				"go/chi":    "overlays/go/ci",
				nextStackID: "overlays/next/ci",
			},
			StackRequires: map[string][]string{nextStackID: {"database:postgres"}},
		}},
	})

	return dir, m
}

func TestResolveStackRequires(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		selection Selection
		want      []string
	}{
		{
			name: "requirement applies on its stack",
			selection: Selection{
				Name: "Web", Kind: "frontend", Stack: nextStackID,
				Features:  []string{"ci"},
				Variables: map[string]string{"package_manager": "pnpm"},
			},
			want: []string{"database:postgres", "ci:github"},
		},
		{
			name: "requirement skipped on other stacks",
			selection: Selection{
				Name: "API", Kind: "backend", Stack: "go/chi",
				Features: []string{"ci"},
			},
			want: []string{"ci:github"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registryDir, m := stackRequiresRegistry(t)

			plan, err := Resolve(m, registryDir, tt.selection)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}

			if got := overlayIDs(plan.Target.Overlays); !slices.Equal(got, tt.want) {
				t.Fatalf("overlays = %v, want %v", got, tt.want)
			}
		})
	}
}
