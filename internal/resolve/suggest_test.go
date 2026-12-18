package resolve

import (
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
)

func TestUnknownFeatureSuggestsClosest(t *testing.T) {
	t.Parallel()

	m := &manifest.Manifest{Features: []manifest.Feature{
		{ID: "cache", Variants: []manifest.Variant{{ID: "redis"}}},
		{ID: "auth", Variants: []manifest.Variant{{ID: "jwt"}}},
	}}

	for requested, want := range map[string]string{
		"redis":          "did you mean cache:redis?",
		"authentication": "did you mean auth?",
		"payments":       "smokeforge list features",
	} {
		if err := unknownFeature(m, requested); !strings.Contains(err.Error(), want) {
			t.Errorf("unknownFeature(%q) = %v, want %q", requested, err, want)
		}
	}
}
