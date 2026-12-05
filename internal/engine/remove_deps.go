package engine

import (
	"fmt"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
)

func expandRemovals(
	m *manifest.Manifest,
	stackID string,
	active []string,
	requested []string,
	cascade bool,
) ([]string, error) {
	removing := initialRemoving(active, requested)
	expanded := append([]string{}, requested...)

	for {
		added, err := addDependentRemovals(m, stackID, active, removing, cascade)
		if err != nil {
			return nil, err
		}

		if len(added) == 0 {
			return expanded, nil
		}

		expanded = append(expanded, added...)
	}
}

func initialRemoving(active, requested []string) map[string]string {
	removing := make(map[string]string, len(requested))

	for _, raw := range requested {
		id, variantID := splitFeature(raw)
		if variantID == "" {
			variantID = activeVariant(active, id)
		}

		removing[id] = variantID
	}

	return removing
}

func addDependentRemovals(
	m *manifest.Manifest,
	stackID string,
	active []string,
	removing map[string]string,
	cascade bool,
) ([]string, error) {
	added := make([]string, 0)

	for _, activeRaw := range active {
		id, variantID := splitFeature(activeRaw)
		if _, alreadyRemoving := removing[id]; alreadyRemoving {
			continue
		}

		feature, ok := findManifestFeature(m, id)
		if !ok {
			continue
		}

		requiredID, blocked := blockingRequirement(feature.RequiresFor(variantID, stackID), removing)
		if !blocked {
			continue
		}

		if !cascade {
			return nil, fmt.Errorf(
				"feature %q is required by %q; use --cascade to remove both",
				requiredID,
				id,
			)
		}

		removing[id] = variantID

		added = append(added, activeRaw)
	}

	return added, nil
}

func blockingRequirement(refs []string, removing map[string]string) (string, bool) {
	for _, ref := range refs {
		requiredID, requiredVariant := splitFeature(ref)

		removedVariant, removingRequired := removing[requiredID]
		if !removingRequired {
			continue
		}

		if requiredVariant != "" && removedVariant != "" && requiredVariant != removedVariant {
			continue
		}

		return requiredID, true
	}

	return "", false
}

func activeVariant(active []string, featureID string) string {
	for _, raw := range active {
		id, variantID := splitFeature(raw)
		if id == featureID {
			return variantID
		}
	}

	return ""
}

func findManifestFeature(m *manifest.Manifest, id string) (manifest.Feature, bool) {
	for _, feature := range m.Features {
		if feature.ID == id {
			return feature, true
		}
	}

	return manifest.Feature{}, false
}
