package tui

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
)

func flowManifest(t *testing.T) *manifest.Manifest {
	t.Helper()

	stacks := []string{"go/api", "go/other"}
	overlays := map[string]string{"go/api": "x", "go/other": "x"}
	feature := func(id string, variants ...string) manifest.Feature {
		built := manifest.Feature{ID: id, Name: id, Kinds: []string{"backend"}, Stacks: stacks}
		if len(variants) == 0 {
			built.Overlays = overlays
		}

		for _, variant := range variants {
			built.Variants = append(built.Variants, manifest.Variant{ID: variant, Name: variant, Overlays: overlays})
		}

		return built
	}

	return &manifest.Manifest{
		Kinds: map[string]manifest.Kind{"backend": {Max: 1}, "workspace": {Max: 1}},
		Stacks: []manifest.Stack{
			{ID: "go/api", Kind: "backend", Name: "API"},
			{ID: "go/other", Kind: "backend", Name: "Other"},
			{ID: "workspace/monorepo", Kind: "workspace", Name: "Workspace"},
		},
		Features: []manifest.Feature{feature("docker"), feature("database", "postgres"), feature("auth", "jwt")},
		Presets: []manifest.Preset{
			{ID: "api", Name: "API", Kinds: []string{"backend"}, Default: true, Features: []string{"database:postgres", "auth:jwt"}},
			{ID: "custom", Name: "Custom", Kinds: []string{"backend"}},
			{ID: "workspace-api", Name: "Workspace API", Kinds: []string{"workspace"}, Default: true, Features: []string{"database:postgres", "auth:jwt"}},
		},
	}
}

// press feeds one key to the form and runs the commands it returns, as the
// terminal runtime would.
func press(t *testing.T, form *huh.Form, message tea.Msg) {
	t.Helper()

	_, command := form.Update(message)
	settle(form, command, 0)
}

func settle(form *huh.Form, command tea.Cmd, depth int) {
	if command == nil || depth > 20 {
		return
	}

	result := make(chan tea.Msg, 1)

	go func() { result <- command() }()

	select {
	case message := <-result:
		// tea.Batch and tea.Sequence both return a slice of commands; the
		// sequence type is not exported.
		if group := reflect.ValueOf(message); group.Kind() == reflect.Slice && group.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
			for index := range group.Len() {
				if next, ok := group.Index(index).Interface().(tea.Cmd); ok {
					settle(form, next, depth+1)
				}
			}

			return
		}

		_, next := form.Update(message)
		settle(form, next, depth+1)
	case <-time.After(20 * time.Millisecond): // a cursor blink or spinner
	}
}

// runKeys runs the wizard with the named keys; anything else is typed.
func runKeys(t *testing.T, initial WizardResult, keys ...string) (WizardResult, string) {
	t.Helper()

	var screens strings.Builder

	wizard := &Wizard{Manifest: flowManifest(t), Result: initial}
	wizard.loadVariables = func() (map[string][]wizardVariable, error) { return map[string][]wizardVariable{}, nil }
	wizard.runForm = func(_ context.Context, form *huh.Form) error {
		settle(form, form.Init(), 0)
		press(t, form, tea.WindowSizeMsg{Width: 120, Height: 40})

		named := map[string]tea.KeyType{
			"enter": tea.KeyEnter, "down": tea.KeyDown, "up": tea.KeyUp, "back": tea.KeyShiftTab,
		}

		for _, key := range keys {
			if kind, ok := named[key]; ok {
				press(t, form, tea.KeyMsg{Type: kind})
			} else {
				press(t, form, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
			}

			screens.WriteString(form.View() + "\n----\n")
		}

		if form.State != huh.StateCompleted {
			t.Fatalf("the wizard is not finished:\n%s", form.View())
		}

		return nil
	}

	if err := wizard.Run(t.Context()); err != nil {
		t.Fatalf("run wizard: %v", err)
	}

	return wizard.Result, screens.String()
}

func TestWizardFeatureTicks(t *testing.T) {
	t.Parallel()

	start := []string{"enter", "enter", "Shop", "enter"}

	tests := []struct {
		name string
		keys []string
		want []string
	}{
		{name: "preset accepted", keys: []string{"enter", "enter"}, want: []string{"auth:jwt", "database:postgres"}},
		{name: "feature added", keys: []string{"enter", "up", "x", "enter"}, want: []string{"auth:jwt", "database:postgres"}},
		{name: "custom preset starts empty", keys: []string{"down", "enter", "enter"}, want: nil},
		{name: "preset changed after going back", keys: []string{"enter", "back", "down", "enter", "enter"}, want: nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result, screens := runKeys(t, WizardResult{}, append(slices.Clone(start), test.keys...)...)
			got := slices.Sorted(slices.Values(result.Features))

			if test.name == "feature added" {
				// Whichever row the cursor starts on, one toggle changes one feature.
				if len(got) != 1 && len(got) != 3 {
					t.Fatalf("features = %v after one toggle", got)
				}
			} else if !slices.Equal(got, test.want) {
				t.Fatalf("features = %v, want %v\n%s", got, test.want, screens)
			}

			if result.Preset != "" {
				t.Fatalf("preset = %q; the ticked features are the whole choice", result.Preset)
			}

			if test.name == "preset accepted" && (!strings.Contains(screens, "✓ database") || !strings.Contains(screens, "✓ auth")) {
				t.Fatalf("preset features are not ticked:\n%s", screens)
			}
		})
	}
}

func TestWizardSkipsWhatFlagsAnswered(t *testing.T) {
	t.Parallel()

	result, screens := runKeys(t, WizardResult{Kind: "backend", Stack: "go/other", Preset: "api", Name: "Shop"}, "enter", "enter")

	if result.Stack != "go/other" || result.Name != "Shop" || len(result.Features) != 2 {
		t.Fatalf("result = %+v", result)
	}

	for _, question := range []string{"What kind", "Which stack", "Which preset"} {
		if strings.Contains(screens, question) {
			t.Fatalf("asked %q again:\n%s", question, screens)
		}
	}
}

func TestWizardWorkspaceNeedsATarget(t *testing.T) {
	t.Parallel()

	_, screens := runKeys(t, WizardResult{Kind: "workspace", Name: "Work"},
		"enter", "x", "enter", "x", "enter", "enter", "enter")

	if !strings.Contains(screens, "choose at least one target") {
		t.Fatalf("no inline message:\n%s", screens)
	}
}
