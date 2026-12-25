package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/project"
	"github.com/BoatengPeter/smokeforge/internal/registry"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
)

const rootDeployment = `# Before you go live

## API

<!-- smokeforge:anchor deployment-api -->

## Web

<!-- smokeforge:anchor deployment-web -->
`

const rootFeatures = `| Feature | Status |
| --- | --- |
| Scaffold | done |
<!-- smokeforge:anchor features -->
`

func scopedOverlay(app string) string {
	return `id: docker
ops:
  - insertBefore:
      file: DEPLOYMENT.md
      anchor: deployment-` + app + `
      scope: project
      content: "- [ ] Build the image: [guide]({{.target_prefix}}docs/DOCKER.md)"
  - insertRow:
      file: FEATURES.md
      anchor: features
      scope: project
      content: "| Docker for ` + app + ` | done |"
`
}

// scopedWorkspace returns a workspace registry in which the docker overlays of
// both apps write to files at the project root.
func scopedWorkspace(t *testing.T) (*registry.Result, string, *resolve.Plan) {
	t.Helper()

	reg, dir := fullstackFixture(t)
	writeFile(t, filepath.Join(dir, "templates", "root", "files", "DEPLOYMENT.md"), rootDeployment)
	writeFile(t, filepath.Join(dir, "templates", "root", "files", "FEATURES.md"), rootFeatures)
	writeFile(t, filepath.Join(dir, "overlays", "api", "docker", "overlay.yaml"), scopedOverlay("api"))
	writeFile(t, filepath.Join(dir, "overlays", "web", "docker", "overlay.yaml"), scopedOverlay("web"))

	// The base file shows how a template tells an app in a workspace apart.
	writeFile(t, filepath.Join(dir, "templates", "api", "files", "DEPLOYMENT.md.tmpl"),
		"{{if .target_prefix}}See the project root.{{else}}Full checklist.{{end}}\n")

	plan, err := resolve.Resolve(reg.Manifest, reg.Dir, resolve.Selection{
		Name: "Acme App", Kind: "fullstack", Backend: "go/api", Frontend: "next",
		Preset: "fullstack-api", Features: []string{"database", "docker"},
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	return &reg, dir, plan
}

func generateInto(t *testing.T, reg *registry.Result, plan *resolve.Plan) string {
	t.Helper()

	target := filepath.Join(t.TempDir(), "acme")
	if _, err := Generate(t.Context(), Request{Registry: reg, Plan: plan, Target: target, NoGit: true}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	return target
}

func TestAppOverlaysFillWorkspaceRoot(t *testing.T) {
	t.Parallel()

	reg, _, plan := scopedWorkspace(t)
	target := generateInto(t, reg, plan)

	deployment := string(mustReadFile(t, filepath.Join(target, "DEPLOYMENT.md")))

	want := `## API

<!-- smokeforge:begin apps/api:docker -->
- [ ] Build the image: [guide](apps/api/docs/DOCKER.md)
<!-- smokeforge:end apps/api:docker -->
<!-- smokeforge:anchor deployment-api -->

## Web

<!-- smokeforge:begin apps/web:docker -->
- [ ] Build the image: [guide](apps/web/docs/DOCKER.md)
`
	if !strings.Contains(deployment, want) {
		t.Fatalf("DEPLOYMENT.md =\n%s", deployment)
	}

	features := string(mustReadFile(t, filepath.Join(target, "FEATURES.md")))

	want = "| Scaffold | done |\n" +
		"| Docker for api | done <!-- smokeforge:row apps/api:docker --> |\n" +
		"| Docker for web | done <!-- smokeforge:row apps/web:docker --> |\n"
	if !strings.Contains(features, want) {
		t.Fatalf("FEATURES.md =\n%s", features)
	}

	if got := string(mustReadFile(t, filepath.Join(target, "apps", "api", "DEPLOYMENT.md"))); got != "See the project root.\n" {
		t.Fatalf("app DEPLOYMENT.md = %q", got)
	}

	again := generateInto(t, reg, plan)
	for _, name := range []string{"DEPLOYMENT.md", "FEATURES.md"} {
		if string(mustReadFile(t, filepath.Join(target, name))) != string(mustReadFile(t, filepath.Join(again, name))) {
			t.Fatalf("%s differs between two generations", name)
		}
	}
}

func TestWorkspaceStateTracksProjectFiles(t *testing.T) {
	t.Parallel()

	reg, _, plan := scopedWorkspace(t)
	target := generateInto(t, reg, plan)

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatalf("load state: %v", err)
	}

	hash, err := project.HashFile(filepath.Join(target, "DEPLOYMENT.md"))
	if err != nil {
		t.Fatal(err)
	}

	recorded := 0

	for _, applied := range state.Applied {
		if _, wrong := applied.Files["DEPLOYMENT.md"]; wrong {
			t.Fatalf("%s records the root file as its own", applied.Target)
		}

		if applied.ProjectFiles["DEPLOYMENT.md"] == hash {
			recorded++
		}
	}

	if recorded != 2 {
		t.Fatalf("%d overlays record DEPLOYMENT.md, want 2", recorded)
	}

	drifts, err := project.CheckDrift(target, state)
	if err != nil || len(drifts) != 0 {
		t.Fatalf("drift after generation = %v, %v", drifts, err)
	}

	writeFile(t, filepath.Join(target, "DEPLOYMENT.md"), "edited\n")

	drifts, err = project.CheckDrift(target, state)
	if err != nil || len(drifts) != 1 || drifts[0].Path != "DEPLOYMENT.md" {
		t.Fatalf("drift after an edit = %v, %v", drifts, err)
	}
}

func TestFailedProjectInsertLeavesNoTarget(t *testing.T) {
	t.Parallel()

	reg, dir, plan := scopedWorkspace(t)
	writeFile(t, filepath.Join(dir, "templates", "root", "files", "FEATURES.md"), "no anchor\n")

	parent := t.TempDir()

	_, err := Generate(t.Context(), Request{Registry: reg, Plan: plan, Target: filepath.Join(parent, "acme"), NoGit: true})
	if err == nil || !strings.Contains(err.Error(), "exactly once") {
		t.Fatalf("error = %v, want anchor error", err)
	}

	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatalf("left behind %v, %v", entries, err)
	}
}

func TestAddAndRemoveProjectScopedFeature(t *testing.T) {
	t.Parallel()

	reg, dir := fixture(t)
	files := filepath.Join(dir, "templates", "plain", "files")
	writeFile(t, filepath.Join(files, "DEPLOYMENT.md"), rootDeployment)
	writeFile(t, filepath.Join(files, "FEATURES.md"), rootFeatures)
	writeFile(t, filepath.Join(dir, "overlays", "metrics", "basic", "overlay.yaml"), scopedOverlay("api"))

	target := generateInto(t, &reg, fixturePlan(t, reg))

	if _, err := Add(t.Context(), AddRequest{ProjectDir: target, Registry: &reg, Features: []string{metricsFeature}}); err != nil {
		t.Fatalf("add: %v", err)
	}

	if got := string(mustReadFile(t, filepath.Join(target, "DEPLOYMENT.md"))); !strings.Contains(got, "(docs/DOCKER.md)") {
		t.Fatalf("DEPLOYMENT.md after add =\n%s", got)
	}

	if got := string(mustReadFile(t, filepath.Join(target, "FEATURES.md"))); !strings.Contains(got, "smokeforge:row docker ") {
		t.Fatalf("FEATURES.md after add =\n%s", got)
	}

	if _, err := Remove(t.Context(), RemoveRequest{ProjectDir: target, Registry: &reg, Features: []string{metricsFeature}}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	for name, want := range map[string]string{"DEPLOYMENT.md": rootDeployment, "FEATURES.md": rootFeatures} {
		if got := string(mustReadFile(t, filepath.Join(target, name))); got != want {
			t.Fatalf("%s after removal =\n%s", name, got)
		}
	}
}
