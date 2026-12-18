package cli

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
	"github.com/BoatengPeter/smokeforge/internal/render"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
)

// defaultProjectName derives a project name from the target directory's base
// name, slugging it when it is not a valid project name as typed.
func defaultProjectName(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}

	absolute, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}

	base := filepath.Base(absolute)
	if resolve.ValidateProjectName(base) == nil {
		return base
	}

	return render.Slug(base)
}

// inferFromPreset fills --kind and --stack from --preset when the manifest
// leaves exactly one choice for each.
func inferFromPreset(selection resolve.Selection, m *manifest.Manifest) resolve.Selection {
	preset := m.FindPreset(selection.Preset)
	if preset == nil {
		return selection
	}

	if strings.TrimSpace(selection.Kind) == "" {
		if kinds := presetKinds(m, preset); len(kinds) == 1 {
			selection.Kind = kinds[0]
		}
	}

	if !usesStackFlag(selection.Kind) || strings.TrimSpace(selection.Stack) != "" {
		return selection
	}

	if stacks := presetStacks(m, preset, selection.Kind); len(stacks) == 1 {
		selection.Stack = stacks[0]
	}

	return selection
}

// inferKindFromStack fills --kind from --stack, which belongs to exactly one kind.
func inferKindFromStack(selection resolve.Selection, m *manifest.Manifest) resolve.Selection {
	if strings.TrimSpace(selection.Kind) != "" {
		return selection
	}

	for _, stack := range m.Stacks {
		if stack.ID == selection.Stack && usesStackFlag(stack.Kind) {
			selection.Kind = stack.Kind
		}
	}

	return selection
}

// unknownPresetError names a mistyped --preset before anything else is asked.
func unknownPresetError(selection resolve.Selection, m *manifest.Manifest) error {
	if strings.TrimSpace(selection.Preset) == "" || m.FindPreset(selection.Preset) != nil {
		return nil
	}

	ids := make([]string, 0, len(m.Presets))
	for _, preset := range m.Presets {
		ids = append(ids, preset.ID)
	}

	return fmt.Errorf("unknown preset %q (use one of: %s)", selection.Preset, strings.Join(ids, ", "))
}

// presetAmbiguityError explains which flag a non-interactive run still needs
// when --preset alone cannot determine the kind or stack.
func presetAmbiguityError(selection resolve.Selection, m *manifest.Manifest) error {
	preset := m.FindPreset(selection.Preset)
	if preset == nil {
		return nil
	}

	if strings.TrimSpace(selection.Kind) == "" {
		return fmt.Errorf(
			"kind is required: preset %q applies to %s (use --kind)",
			preset.ID,
			strings.Join(presetKinds(m, preset), ", "),
		)
	}

	if !usesStackFlag(selection.Kind) || strings.TrimSpace(selection.Stack) != "" {
		return nil
	}

	if stacks := presetStacks(m, preset, selection.Kind); len(stacks) > 1 {
		return fmt.Errorf(
			"stack is required: preset %q supports %s for kind %q (use --stack)",
			preset.ID,
			strings.Join(stacks, ", "),
			selection.Kind,
		)
	}

	return nil
}

func usesStackFlag(kind string) bool {
	return kind != "" && kind != fullstackKind && kind != workspaceKind
}

func presetKinds(m *manifest.Manifest, preset *manifest.Preset) []string {
	candidates := preset.Kinds
	if len(candidates) == 0 {
		candidates = slices.Collect(maps.Keys(m.Kinds))
	}

	kinds := make([]string, 0, len(candidates))

	for _, kind := range candidates {
		if !slices.Contains(kinds, kind) && hasStackOfKind(m, kind) {
			kinds = append(kinds, kind)
		}
	}

	slices.Sort(kinds)

	return kinds
}

func presetStacks(m *manifest.Manifest, preset *manifest.Preset, kind string) []string {
	stacks := make([]string, 0, len(m.Stacks))

	for _, stack := range m.Stacks {
		if stack.Kind != kind {
			continue
		}

		if len(preset.Stacks) > 0 && !slices.Contains(preset.Stacks, stack.ID) {
			continue
		}

		stacks = append(stacks, stack.ID)
	}

	return stacks
}

func hasStackOfKind(m *manifest.Manifest, kind string) bool {
	return slices.ContainsFunc(m.Stacks, func(stack manifest.Stack) bool {
		return stack.Kind == kind
	})
}
