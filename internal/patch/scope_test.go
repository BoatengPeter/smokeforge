package patch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/render"
)

func projectOverlay() *Overlay {
	link := "- [Auth]({{.target_prefix}}docs/AUTH.md)"

	return &Overlay{ID: "auth:jwt", Ops: []Op{
		{InsertAfter: &Insert{File: "app.go", Anchor: "imports", Content: "import _ \"embed\""}},
		{InsertBefore: &Insert{File: "DEPLOYMENT.md", Anchor: "deployment-api", Content: link, Scope: ScopeProject}},
		{InsertRow: &Insert{File: "FEATURES.md", Anchor: "features", Content: "| Auth | done |", Scope: ScopeProject}},
	}}
}

func TestProjectScopeInWorkspace(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	app := filepath.Join(root, "apps", "api")

	if err := os.MkdirAll(app, 0o750); err != nil {
		t.Fatal(err)
	}

	writeText(t, filepath.Join(app, "app.go"), "package app\n\n// smokeforge:anchor imports\n")
	writeText(t, filepath.Join(app, "DEPLOYMENT.md"), "app copy\n")
	writeText(t, filepath.Join(root, "DEPLOYMENT.md"), "## API\n\n<!-- smokeforge:anchor deployment-api -->\n")
	writeText(t, filepath.Join(root, "FEATURES.md"), featureTable)

	overlay := projectOverlay()
	options := ApplyOptions{
		Root: app, OverlayDir: t.TempDir(), TargetPath: "apps/api",
		Renderer: render.New("app", nil).ForTarget("apps/api"),
	}

	applied, err := Apply(t.Context(), overlay, options)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	if strings.Join(applied.Files, ",") != "app.go" {
		t.Fatalf("app files = %v, want only app.go", applied.Files)
	}

	options.Root = root

	shared, err := ApplyProject(t.Context(), overlay, options)
	if err != nil {
		t.Fatalf("apply project: %v", err)
	}

	if strings.Join(shared.Files, ",") != "DEPLOYMENT.md,FEATURES.md" {
		t.Fatalf("project files = %v", shared.Files)
	}

	// Two apps can select the same feature, so a shared file needs the app in the marker.
	if strings.Join(shared.Markers, ",") != "apps/api:auth:jwt" {
		t.Fatalf("project markers = %v", shared.Markers)
	}

	got := string(mustReadFile(t, filepath.Join(root, "DEPLOYMENT.md")))
	for _, want := range []string{"[Auth](apps/api/docs/AUTH.md)", "smokeforge:begin apps/api:auth:jwt "} {
		if !strings.Contains(got, want) {
			t.Fatalf("DEPLOYMENT.md is missing %q:\n%s", want, got)
		}
	}

	if got := string(mustReadFile(t, filepath.Join(app, "DEPLOYMENT.md"))); got != "app copy\n" {
		t.Fatalf("the app's own file changed: %q", got)
	}
}

func TestProjectScopeInStandaloneProject(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	files := map[string]string{
		"app.go":        "package app\n\n// smokeforge:anchor imports\n",
		"DEPLOYMENT.md": "<!-- smokeforge:anchor deployment-api -->\n",
		"FEATURES.md":   featureTable,
	}

	for name, content := range files {
		writeText(t, filepath.Join(root, name), content)
	}

	renderer := render.New("app", nil)

	applied, err := Apply(t.Context(), projectOverlay(), ApplyOptions{Root: root, OverlayDir: t.TempDir(), Renderer: renderer})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	if strings.Join(applied.Files, ",") != "app.go,DEPLOYMENT.md,FEATURES.md" || strings.Join(applied.Markers, ",") != "auth:jwt" {
		t.Fatalf("applied = %+v", applied)
	}

	if got := string(mustReadFile(t, filepath.Join(root, "DEPLOYMENT.md"))); !strings.Contains(got, "[Auth](docs/AUTH.md)") {
		t.Fatalf("DEPLOYMENT.md =\n%s", got)
	}

	if err := Remove(t.Context(), projectOverlay(), RemoveOptions{Root: root, Renderer: renderer}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	for name, content := range files {
		if got := string(mustReadFile(t, filepath.Join(root, name))); got != content {
			t.Fatalf("%s after removal =\n%s", name, got)
		}
	}
}

func TestScopeValidation(t *testing.T) {
	t.Parallel()

	overlay := &Overlay{ID: "x", Ops: []Op{{InsertAfter: &Insert{File: "a.md", Anchor: "a", Scope: "galaxy"}}}}
	if err := overlay.Validate(); err == nil || !strings.Contains(err.Error(), `scope "galaxy"`) {
		t.Fatalf("error = %v, want unknown scope", err)
	}

	overlay.Ops[0].InsertAfter = &Insert{File: "../a.md", Anchor: "a", Scope: ScopeProject}
	if err := overlay.Validate(); err == nil || !strings.Contains(err.Error(), "safe relative path") {
		t.Fatalf("error = %v, want unsafe path", err)
	}

	manifest := filepath.Join(t.TempDir(), "overlay.yaml")
	writeText(t, manifest, "id: x\nops:\n  - addFiles:\n      - {path: a.md, dest: a.md, scope: project}\n")

	if _, err := LoadOverlayFile(manifest); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("error = %v, want addFiles to reject scope", err)
	}
}

func TestApplyProjectStaysInsideProject(t *testing.T) {
	t.Parallel()

	overlay := &Overlay{ID: "x", Ops: []Op{{
		InsertAfter: &Insert{File: "{{.up}}/a.md", Anchor: "a", Scope: ScopeProject},
	}}}

	_, err := ApplyProject(t.Context(), overlay, ApplyOptions{
		Root: t.TempDir(), OverlayDir: t.TempDir(), TargetPath: "apps/api",
		Renderer: render.New("app", map[string]string{"up": ".."}),
	})
	if err == nil || !strings.Contains(err.Error(), "safe relative path") {
		t.Fatalf("error = %v, want unsafe path", err)
	}
}
