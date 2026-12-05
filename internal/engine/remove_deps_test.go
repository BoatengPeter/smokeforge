package engine

import (
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
)

func TestExpandRemovalsHonorsStackRequires(t *testing.T) {
	t.Parallel()

	m := &manifest.Manifest{Features: []manifest.Feature{
		{ID: "testing", Variants: []manifest.Variant{{ID: "e2e"}}},
		{ID: "ci", Variants: []manifest.Variant{{
			ID:            "github",
			StackRequires: map[string][]string{"next": {"testing:e2e"}},
		}}},
	}}
	active := []string{"testing:e2e", "ci:github"}

	if _, err := expandRemovals(m, "next", active, []string{"testing"}, false); err == nil ||
		!strings.Contains(err.Error(), "required by") {
		t.Fatalf("next: error = %v, want required-by error", err)
	}

	got, err := expandRemovals(m, "next", active, []string{"testing"}, true)
	if err != nil || len(got) != 2 {
		t.Fatalf("next cascade = %v, %v; want testing and ci", got, err)
	}

	if _, err := expandRemovals(m, "desktop/egui", active, []string{"testing"}, false); err != nil {
		t.Fatalf("other stack: unexpected error %v", err)
	}
}
