package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/project"
	"github.com/BoatengPeter/smokeforge/internal/registry"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
)

const metricsFeature = "metrics"

func projectWithFeatures(t *testing.T, features []string) (string, registry.Result) {
	t.Helper()

	reg, _ := fixture(t)

	plan, err := resolve.Resolve(reg.Manifest, reg.Dir, resolve.Selection{
		Name:      "Acme App",
		Kind:      "backend",
		Stack:     "test/plain",
		Features:  features,
		Variables: map[string]string{"module_path": "example.com/acme"},
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	target := filepath.Join(t.TempDir(), "app")
	if _, err := Generate(t.Context(), Request{
		Registry: &reg,
		Plan:     plan,
		Target:   target,
		NoGit:    true,
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	return target, reg
}

func addMetrics(t *testing.T) (string, registry.Result, *MutationResult) {
	t.Helper()

	target, reg := projectWithFeatures(t, nil)

	result, err := Add(t.Context(), AddRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{metricsFeature},
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	return target, reg, result
}

func TestAddFeature(t *testing.T) {
	t.Parallel()

	target, _, result := addMetrics(t)

	if len(result.Added) != 1 || result.Added[0] != metricsFeature {
		t.Fatalf("added = %v", result.Added)
	}

	metrics := mustReadFile(t, filepath.Join(target, "internal", metricsFeature, "metrics.go"))
	if !strings.Contains(string(metrics), "acme") {
		t.Fatalf("metrics file not rendered:\n%s", metrics)
	}

	envFile := mustReadFile(t, filepath.Join(target, ".env.example"))
	if !strings.Contains(string(envFile), "METRICS_ENABLED=1") {
		t.Fatalf(".env.example missing metrics key:\n%s", envFile)
	}
}

func TestAddFeatureState(t *testing.T) {
	t.Parallel()

	target, _, _ := addMetrics(t)

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	if len(state.Applied) != 1 || state.Applied[0].Overlay != metricsFeature {
		t.Fatalf("applied = %+v", state.Applied)
	}

	if len(state.Applied[0].Env) != 1 || state.Applied[0].Env[0] != "METRICS_ENABLED" {
		t.Fatalf("env keys = %+v", state.Applied[0].Env)
	}

	if len(state.Targets[0].Features) != 1 || state.Targets[0].Features[0] != metricsFeature {
		t.Fatalf("features = %+v", state.Targets[0].Features)
	}

	lock, err := project.LoadLock(target)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := lock.Overlays["overlays/metrics/basic"]; !ok {
		t.Fatalf("lock overlays = %+v", lock.Overlays)
	}

	drift, err := project.CheckDrift(target, state)
	if err != nil {
		t.Fatal(err)
	}

	if len(drift) != 0 {
		t.Fatalf("drift after add = %+v", drift)
	}
}

func TestAddRejectsAlreadyAppliedFeature(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{metricsFeature})

	_, err := Add(t.Context(), AddRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{metricsFeature},
	})
	if err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("error = %v, want already-applied error", err)
	}
}

func TestAddAutoAddsRequiredFeature(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, nil)

	result, err := Add(t.Context(), AddRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{"dashboard"},
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	if strings.Join(result.Added, ",") != "metrics,dashboard" {
		t.Fatalf("added = %v, want metrics,dashboard", result.Added)
	}

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(state.Targets[0].Features, ",") != "metrics,dashboard" {
		t.Fatalf("features = %v", state.Targets[0].Features)
	}
}

func TestRemoveRejectsRequiredFeature(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"metrics", "dashboard"})

	_, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{"metrics"},
	})
	if err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("error = %v, want required-by error", err)
	}

	if !strings.Contains(err.Error(), "dashboard") {
		t.Fatalf("error %q does not name dependent feature", err)
	}
}

func TestRemoveCascadesDependents(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"metrics", "dashboard"})

	result, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{"metrics"},
		Cascade:    true,
	})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	if strings.Join(result.Removed, ",") != "dashboard,metrics" {
		t.Fatalf("removed = %v, want dashboard,metrics", result.Removed)
	}

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	if len(state.Applied) != 0 || len(state.Targets[0].Features) != 0 {
		t.Fatalf("state not cleaned: %+v", state)
	}
}

func TestRemoveFeature(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{metricsFeature})

	result, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{metricsFeature},
	})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	if len(result.Removed) != 1 || result.Removed[0] != metricsFeature {
		t.Fatalf("removed = %v", result.Removed)
	}

	if _, err := os.Stat(filepath.Join(target, "internal", metricsFeature, "metrics.go")); !os.IsNotExist(err) {
		t.Fatalf("metrics file still exists: %v", err)
	}

	envFile := mustReadFile(t, filepath.Join(target, ".env.example"))
	if strings.Contains(string(envFile), "METRICS_ENABLED") {
		t.Fatalf(".env.example still has metrics key:\n%s", envFile)
	}

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	if len(state.Applied) != 0 || len(state.Targets[0].Features) != 0 {
		t.Fatalf("state not cleaned: %+v", state)
	}

	lock, err := project.LoadLock(target)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := lock.Overlays["overlays/metrics/basic"]; ok {
		t.Fatalf("lock still has metrics overlay: %+v", lock.Overlays)
	}
}

func TestRemoveMarkerFeature(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"logging"})

	if _, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{"logging"},
	}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	mainContent := mustReadFile(t, filepath.Join(target, "main.go"))
	if strings.Contains(string(mainContent), "smokeforge:begin logging") {
		t.Fatalf("markers remain:\n%s", mainContent)
	}

	if _, err := os.Stat(filepath.Join(target, "internal", "log", "logger.go")); !os.IsNotExist(err) {
		t.Fatalf("logger file still exists: %v", err)
	}
}

func TestRemoveRejectsNonAppliedFeature(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, nil)

	_, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{metricsFeature},
	})
	if err == nil || !strings.Contains(err.Error(), "not applied") {
		t.Fatalf("error = %v, want not-applied error", err)
	}
}

func TestAddRejectsDrift(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"logging"})

	mainPath := filepath.Join(target, "main.go")

	content := mustReadFile(t, mainPath)
	if err := os.WriteFile(mainPath, append(content, []byte("// user edit\n")...), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Add(t.Context(), AddRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{metricsFeature},
	})

	var driftErr *DriftError
	if !errors.As(err, &driftErr) {
		t.Fatalf("error = %v, want DriftError", err)
	}

	if len(driftErr.Drifts) == 0 || driftErr.Drifts[0].Path != "main.go" {
		t.Fatalf("drifts = %+v", driftErr.Drifts)
	}
}

func TestAddForceOverridesDrift(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"logging"})

	mainPath := filepath.Join(target, "main.go")

	content := mustReadFile(t, mainPath)
	if err := os.WriteFile(mainPath, append(content, []byte("// user edit\n")...), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Add(t.Context(), AddRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{metricsFeature},
		Force:      true,
	}); err != nil {
		t.Fatalf("force add: %v", err)
	}

	updated := mustReadFile(t, mainPath)
	if !strings.Contains(string(updated), "// user edit") {
		t.Fatal("user edit was lost")
	}
}

func TestRemoveRejectsDrift(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"logging"})

	mainPath := filepath.Join(target, "main.go")

	content := mustReadFile(t, mainPath)
	if err := os.WriteFile(mainPath, append(content, []byte("// user edit\n")...), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target,
		Registry:   &reg,
		Features:   []string{"logging"},
	})

	var driftErr *DriftError
	if !errors.As(err, &driftErr) {
		t.Fatalf("error = %v, want DriftError", err)
	}
}

func TestAddRollsBackOnFailure(t *testing.T) {
	t.Parallel()

	_, registryDir := fixture(t)
	writeFile(
		t,
		filepath.Join(registryDir, "overlays", metricsFeature, "basic", "overlay.yaml"),
		metricsOverlayYAML+"  - insertAfter:\n      file: main.go\n      anchor: missing\n      content: 'x'\n",
	)

	loaded, err := registry.Load(t.Context(), registry.Options{Source: registryDir})
	if err != nil {
		t.Fatal(err)
	}

	plan, err := resolve.Resolve(loaded.Manifest, loaded.Dir, resolve.Selection{
		Name:      "Acme App",
		Kind:      "backend",
		Stack:     "test/plain",
		Variables: map[string]string{"module_path": "example.com/acme"},
	})
	if err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "app")
	if _, err := Generate(t.Context(), Request{
		Registry: loaded,
		Plan:     plan,
		Target:   target,
		NoGit:    true,
	}); err != nil {
		t.Fatal(err)
	}

	beforeEnv := mustReadFile(t, filepath.Join(target, ".env.example"))

	_, err = Add(t.Context(), AddRequest{
		ProjectDir: target,
		Registry:   loaded,
		Features:   []string{metricsFeature},
	})
	if err == nil || !strings.Contains(err.Error(), "anchor") {
		t.Fatalf("error = %v, want anchor error", err)
	}

	if _, statErr := os.Stat(filepath.Join(target, "internal", metricsFeature, "metrics.go")); !os.IsNotExist(statErr) {
		t.Fatalf("metrics file survived rollback: %v", statErr)
	}

	afterEnv := mustReadFile(t, filepath.Join(target, ".env.example"))
	if string(beforeEnv) != string(afterEnv) {
		t.Fatalf("env file changed after rollback:\nbefore:\n%s\nafter:\n%s", beforeEnv, afterEnv)
	}

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	if len(state.Applied) != 0 {
		t.Fatalf("state advanced after rollback: %+v", state.Applied)
	}
}

const moduleB = "example.com/b"

// dependencyProject generates a project whose metrics overlay adds a Go module.
func dependencyProject(t *testing.T) (string, *registry.Result) {
	t.Helper()

	_, registryDir := fixture(t)
	writeFile(t, filepath.Join(registryDir, "overlays", metricsFeature, "basic", "overlay.yaml"),
		metricsOverlayYAML+"  - addDependency: {file: go.mod, module: "+moduleB+", version: v1.2.3}\n")

	loaded, err := registry.Load(t.Context(), registry.Options{Source: registryDir})
	if err != nil {
		t.Fatal(err)
	}

	plan, err := resolve.Resolve(loaded.Manifest, loaded.Dir, resolve.Selection{
		Name:      "Acme App",
		Kind:      "backend",
		Stack:     "test/plain",
		Features:  []string{metricsFeature},
		Variables: map[string]string{"module_path": "example.com/acme"},
	})
	if err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "app")
	if _, err := Generate(t.Context(), Request{Registry: loaded, Plan: plan, Target: target, NoGit: true}); err != nil {
		t.Fatal(err)
	}

	return target, loaded
}

// tidiedGoMod is what the go command makes of the generated go.mod: grouped,
// with an indirect module, and with its own toolchain line.
const tidiedGoMod = `module example.com/acme

go 1.26

toolchain go1.26.12

require (
	example.com/b v1.2.3
	example.com/mine v0.1.0
)

require example.com/c v0.9.0 // indirect
`

func TestRemoveReversesDependencyAfterTidy(t *testing.T) {
	t.Parallel()

	target, reg := dependencyProject(t)
	goMod := filepath.Join(target, "go.mod")

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	if state.SchemaVersion != 2 {
		t.Errorf("schemaVersion = %d, want 2 once changes are recorded", state.SchemaVersion)
	}

	writeFile(t, goMod, tidiedGoMod)

	if _, err := Add(t.Context(), AddRequest{
		ProjectDir: target, Registry: reg, Features: []string{"logging"},
	}); err != nil {
		t.Fatalf("add after tidy: %v", err)
	}

	result, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target, Registry: reg, Features: []string{metricsFeature},
	})
	if err != nil {
		t.Fatalf("remove after tidy: %v", err)
	}

	got := string(mustReadFile(t, goMod))
	if strings.Contains(got, moduleB) || !strings.Contains(got, "example.com/mine v0.1.0") {
		t.Errorf("go.mod after removal:\n%s", got)
	}

	if len(result.Refresh) != 1 || result.Refresh[0] != "go mod tidy" {
		t.Errorf("refresh = %v, want go mod tidy", result.Refresh)
	}
}

func TestRemoveRefusesChangedDependency(t *testing.T) {
	t.Parallel()

	target, reg := dependencyProject(t)
	goMod := filepath.Join(target, "go.mod")
	edited := strings.Replace(string(mustReadFile(t, goMod)), "v1.2.3", "v1.3.0", 1)
	writeFile(t, goMod, edited)

	_, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target, Registry: reg, Features: []string{metricsFeature},
	})
	if err == nil {
		t.Fatal("removed a dependency whose version was changed by hand")
	}

	for _, want := range []string{"go.mod", moduleB, "v1.2.3", "v1.3.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}

	mustReadFile(t, filepath.Join(target, "internal", metricsFeature, "metrics.go"))

	if got := string(mustReadFile(t, goMod)); got != edited {
		t.Errorf("go.mod changed despite the refusal:\n%s", got)
	}
}

func TestRemoveRestoresDependencyOnFailure(t *testing.T) {
	t.Parallel()

	target, reg := dependencyProject(t)
	before := string(mustReadFile(t, filepath.Join(target, "go.mod")))

	// The architecture map is written last, and cannot replace a directory.
	architecture := filepath.Join(target, "ARCHITECTURE.md")
	if err := os.Remove(architecture); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(architecture, 0o750); err != nil {
		t.Fatal(err)
	}

	if _, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target, Registry: reg, Features: []string{metricsFeature},
	}); err == nil {
		t.Fatal("remove succeeded, want a failure")
	}

	if got := string(mustReadFile(t, filepath.Join(target, "go.mod"))); got != before {
		t.Errorf("go.mod was not restored:\n%s", got)
	}
}

func TestRemoveRefusesOverlayAppliedWithoutRecord(t *testing.T) {
	t.Parallel()

	target, reg := dependencyProject(t)

	// A project from an older CLI has no record of what the overlay changed.
	state, err := project.LoadState(target)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := project.LoadLock(target)
	if err != nil {
		t.Fatal(err)
	}

	state.Applied[0].Changes = nil
	if err := project.WriteState(target, state, lock); err != nil {
		t.Fatal(err)
	}

	_, err = Remove(t.Context(), RemoveRequest{
		ProjectDir: target, Registry: reg, Features: []string{metricsFeature},
	})
	if err == nil || !strings.Contains(err.Error(), "remove it manually") {
		t.Fatalf("error = %v, want a manual-removal error", err)
	}

	mustReadFile(t, filepath.Join(target, "internal", metricsFeature, "metrics.go"))
}

func TestRemoveOverlayThatPatchesItsOwnFile(t *testing.T) {
	t.Parallel()

	target, reg := projectWithFeatures(t, []string{"config"})
	config := filepath.Join(target, "config.yaml")
	generated := string(mustReadFile(t, config))
	request := RemoveRequest{ProjectDir: target, Registry: &reg, Features: []string{"config"}}

	// Removal deletes this file, so any edit to it counts as drift.
	writeFile(t, config, generated+"mine: true\n")

	if _, err := Remove(t.Context(), request); err == nil {
		t.Fatal("deleted a file with the user's edits")
	}

	writeFile(t, config, generated)

	if _, err := Remove(t.Context(), request); err != nil {
		t.Fatalf("remove: %v", err)
	}

	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Errorf("config.yaml still exists: %v", err)
	}
}

// nestedMetricsProject generates a project whose metrics overlay also ships
// files in nested directories of its own.
func nestedMetricsProject(t *testing.T) (string, *registry.Result) {
	t.Helper()

	_, registryDir := fixture(t)
	overlayDir := filepath.Join(registryDir, "overlays", metricsFeature, "basic")
	writeFile(t, filepath.Join(overlayDir, "files", "deep.txt"), "deep\n")
	writeFile(t, filepath.Join(overlayDir, "overlay.yaml"), metricsOverlayYAML+
		"  - addFiles:\n"+
		"      - {path: deep.txt, dest: config/telemetry/rules/deep.txt}\n"+
		"      - {path: deep.txt, dest: config/telemetry/top.txt}\n")

	loaded, err := registry.Load(t.Context(), registry.Options{Source: registryDir})
	if err != nil {
		t.Fatal(err)
	}

	plan, err := resolve.Resolve(loaded.Manifest, loaded.Dir, resolve.Selection{
		Name:      "Acme App",
		Kind:      "backend",
		Stack:     "test/plain",
		Features:  []string{metricsFeature},
		Variables: map[string]string{"module_path": "example.com/acme"},
	})
	if err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "app")
	if _, err := Generate(t.Context(), Request{Registry: loaded, Plan: plan, Target: target, NoGit: true}); err != nil {
		t.Fatal(err)
	}

	return target, loaded
}

func TestRemoveDeletesDirectoriesLeftEmpty(t *testing.T) {
	t.Parallel()

	target, reg := nestedMetricsProject(t)
	// A file of the user's own keeps its directory, but not the empty ones beside it.
	writeFile(t, filepath.Join(target, "internal", "mine.go"), "package internal\n")

	if _, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target, Registry: reg, Features: []string{metricsFeature},
	}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	for _, gone := range []string{"config", filepath.Join("internal", metricsFeature)} {
		if _, err := os.Stat(filepath.Join(target, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still exists: %v", gone, err)
		}
	}

	if _, err := os.Stat(filepath.Join(target, "internal", "mine.go")); err != nil {
		t.Errorf("the user's file is gone: %v", err)
	}
}

func TestRemoveRestoresDirectoriesOnFailure(t *testing.T) {
	t.Parallel()

	target, reg := nestedMetricsProject(t)
	nested := filepath.Join(target, "config", "telemetry", "rules")

	before, err := os.Stat(nested)
	if err != nil {
		t.Fatal(err)
	}

	// The architecture map is written after the overlay is reverted, and cannot
	// replace a directory.
	architecture := filepath.Join(target, "ARCHITECTURE.md")
	if err := os.Remove(architecture); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(architecture, 0o750); err != nil {
		t.Fatal(err)
	}

	if _, err := Remove(t.Context(), RemoveRequest{
		ProjectDir: target, Registry: reg, Features: []string{metricsFeature},
	}); err == nil {
		t.Fatal("remove succeeded, want a failure")
	}

	mustReadFile(t, filepath.Join(nested, "deep.txt"))

	after, err := os.Stat(nested)
	if err != nil {
		t.Fatal(err)
	}

	if after.Mode() != before.Mode() {
		t.Errorf("directory mode = %s, want %s", after.Mode(), before.Mode())
	}
}
