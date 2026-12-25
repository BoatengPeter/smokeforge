package engine

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/project"
	"github.com/BoatengPeter/smokeforge/internal/registry"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
)

const (
	deploymentFile = "DEPLOYMENT.md"
	featuresFile   = "FEATURES.md"
)

// markdownProject returns a standalone project whose metrics feature adds a
// block to DEPLOYMENT.md and a row to FEATURES.md.
func markdownProject(t *testing.T) (string, *registry.Result) {
	t.Helper()

	reg, dir := fixture(t)
	files := filepath.Join(dir, "templates", "plain", "files")
	writeFile(t, filepath.Join(files, deploymentFile), rootDeployment)
	writeFile(t, filepath.Join(files, featuresFile), rootFeatures)
	writeFile(t, filepath.Join(dir, "overlays", "metrics", "basic", "overlay.yaml"), scopedOverlay("api"))

	plan, err := resolve.Resolve(reg.Manifest, reg.Dir, resolve.Selection{
		Name: "Acme App", Kind: "backend", Stack: "test/plain", Features: []string{metricsFeature},
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	return generateInto(t, &reg, plan), &reg
}

func replaceIn(t *testing.T, path, from, to string) {
	t.Helper()

	content := string(mustReadFile(t, path))
	if strings.Count(content, from) != 1 {
		t.Fatalf("%s does not hold %q once:\n%s", path, from, content)
	}

	writeFile(t, path, strings.Replace(content, from, to, 1))
}

func driftOf(t *testing.T, target string) []project.Drift {
	t.Helper()

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatalf("load state: %v", err)
	}

	drifts, err := project.CheckDrift(target, state)
	if err != nil {
		t.Fatalf("check drift: %v", err)
	}

	return drifts
}

func TestEditsAroundMarkdownInsertsAreNotDrift(t *testing.T) {
	t.Parallel()

	target, reg := markdownProject(t)
	replaceIn(t, filepath.Join(target, deploymentFile), "## API\n", "## API\n\nOur own note.\n")
	replaceIn(t, filepath.Join(target, deploymentFile), "- [ ] Build the image", "- [x] Build the image")
	replaceIn(t, filepath.Join(target, featuresFile), "| Scaffold | done |\n", "| Scaffold | done |\n| Invoices | done |\n")

	if drifts := driftOf(t, target); len(drifts) != 0 {
		t.Fatalf("drift = %v", drifts)
	}

	if _, err := Add(t.Context(), AddRequest{ProjectDir: target, Registry: reg, Features: []string{"logging"}}); err != nil {
		t.Fatalf("add: %v", err)
	}

	if _, err := Remove(t.Context(), RemoveRequest{ProjectDir: target, Registry: reg, Features: []string{metricsFeature}}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	for name, want := range map[string]string{
		deploymentFile: strings.Replace(rootDeployment, "## API\n", "## API\n\nOur own note.\n", 1),
		featuresFile:   strings.Replace(rootFeatures, "| Scaffold | done |\n", "| Scaffold | done |\n| Invoices | done |\n", 1),
	} {
		if got := string(mustReadFile(t, filepath.Join(target, name))); got != want {
			t.Fatalf("%s after removal =\n%s\nwant\n%s", name, got, want)
		}
	}
}

func TestChangedMarkdownInsertsAreDrift(t *testing.T) {
	t.Parallel()

	row := "| Docker for api | done <!-- smokeforge:row docker --> |\n"

	tests := []struct {
		name, file, from, to string
	}{
		{"block text", deploymentFile, "Build the image", "Skip the image"},
		{"text added to the block", deploymentFile, "- [ ] Build", "- [ ] Mine\n- [ ] Build"},
		{"block deleted", deploymentFile, "<!-- smokeforge:begin docker -->\n- [ ] Build the image: [guide](docs/DOCKER.md)\n<!-- smokeforge:end docker -->\n", ""},
		{"block end deleted", deploymentFile, "<!-- smokeforge:end docker -->\n", ""},
		{"row text", featuresFile, "Docker for api", "Podman for api"},
		{"row deleted", featuresFile, row, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			target, reg := markdownProject(t)
			replaceIn(t, filepath.Join(target, tt.file), tt.from, tt.to)

			drifts := driftOf(t, target)
			if len(drifts) != 1 || drifts[0].Path != tt.file || drifts[0].Key != "docker" {
				t.Fatalf("drift = %v, want the docker insert in %s", drifts, tt.file)
			}

			var drift *DriftError

			_, err := Add(t.Context(), AddRequest{ProjectDir: target, Registry: reg, Features: []string{"logging"}})
			if !errors.As(err, &drift) {
				t.Fatalf("add error = %v, want drift", err)
			}

			_, err = Remove(t.Context(), RemoveRequest{ProjectDir: target, Registry: reg, Features: []string{metricsFeature}})
			if !errors.As(err, &drift) {
				t.Fatalf("remove error = %v, want drift", err)
			}
		})
	}
}

func TestReformattedTableIsNotDrift(t *testing.T) {
	t.Parallel()

	target, _ := markdownProject(t)
	replaceIn(t, filepath.Join(target, featuresFile), "| Docker for api | done <!--", "| Docker for api   | done   <!--")

	if drifts := driftOf(t, target); len(drifts) != 0 {
		t.Fatalf("drift = %v", drifts)
	}
}

func TestMarkdownFileFromOverlayKeepsWholeFileDrift(t *testing.T) {
	t.Parallel()

	reg, dir := fixture(t)
	metrics := filepath.Join(dir, "overlays", "metrics", "basic")
	writeFile(t, filepath.Join(metrics, "files", "GUIDE.md"), "# Guide\n\n<!-- smokeforge:anchor guide -->\n")
	writeFile(t, filepath.Join(metrics, "overlay.yaml"),
		"id: metrics\nops:\n  - addFiles:\n      - {path: GUIDE.md, dest: GUIDE.md}\n"+
			"  - insertBefore: {file: GUIDE.md, anchor: guide, content: Metrics.}\n")
	writeFile(t, filepath.Join(dir, "overlays", "dashboard", "basic", "overlay.yaml"),
		"id: dashboard\nops:\n  - insertBefore: {file: GUIDE.md, anchor: guide, content: Dashboard.}\n")

	plan, err := resolve.Resolve(reg.Manifest, reg.Dir, resolve.Selection{
		Name: "Acme App", Kind: "backend", Stack: "test/plain", Features: []string{"dashboard"},
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	target := generateInto(t, &reg, plan)
	replaceIn(t, filepath.Join(target, "GUIDE.md"), "# Guide\n", "# Our guide\n")

	if drifts := driftOf(t, target); len(drifts) != 1 || drifts[0].Path != "GUIDE.md" || drifts[0].Key != "" {
		t.Fatalf("drift = %v, want the whole GUIDE.md", drifts)
	}
}

func TestWorkspaceRootInsertDrift(t *testing.T) {
	t.Parallel()

	reg, _, plan := scopedWorkspace(t)
	target := generateInto(t, reg, plan)
	path := filepath.Join(target, deploymentFile)

	replaceIn(t, path, "## Web\n", "## Web\n\nOur own note.\n")

	if drifts := driftOf(t, target); len(drifts) != 0 {
		t.Fatalf("drift = %v", drifts)
	}

	replaceIn(t, path, "(apps/web/docs/DOCKER.md)", "(elsewhere.md)")

	drifts := driftOf(t, target)
	if len(drifts) != 1 || drifts[0].Path != deploymentFile || drifts[0].Key != "apps/web:docker" {
		t.Fatalf("drift = %v, want only the web block", drifts)
	}
}
