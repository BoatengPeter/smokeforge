package patch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/render"
)

const featureTable = `# Features

| Feature | Status |
| --- | --- |
| Scaffold | done |
<!-- smokeforge:anchor features -->

After the table.
`

func rowOverlay(id, content string) *Overlay {
	return &Overlay{ID: id, Ops: []Op{{
		InsertRow: &Insert{File: "FEATURES.md", Anchor: "features", Content: content},
	}}}
}

func TestInsertRowKeepsTableWhole(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := filepath.Join(root, "FEATURES.md")
	writeText(t, path, featureTable)

	options := ApplyOptions{Root: root, OverlayDir: t.TempDir(), Renderer: render.New("app", nil)}

	overlays := []*Overlay{
		rowOverlay("cache:redis", "| Cache for {{.project_name}} | done |\n"),
		rowOverlay("queue:rabbitmq", "| Queue | done |"),
	}
	// Applying an overlay again changes nothing.
	for _, overlay := range append(overlays, overlays[0]) {
		applied, err := Apply(t.Context(), overlay, options)
		if err != nil {
			t.Fatalf("apply %s: %v", overlay.ID, err)
		}

		if strings.Join(applied.Files, ",") != "FEATURES.md" || strings.Join(applied.Markers, ",") != overlay.ID {
			t.Fatalf("applied = %+v", applied)
		}
	}

	want := strings.Replace(featureTable, "| Scaffold | done |\n",
		"| Scaffold | done |\n"+
			"| Cache for app | done <!-- smokeforge:row cache:redis --> |\n"+
			"| Queue | done <!-- smokeforge:row queue:rabbitmq --> |\n", 1)
	if got := string(mustReadFile(t, path)); got != want {
		t.Fatalf("table =\n%s\nwant\n%s", got, want)
	}

	for _, overlay := range overlays {
		if err := Remove(t.Context(), overlay, RemoveOptions{Root: root, Renderer: options.Renderer}); err != nil {
			t.Fatalf("remove %s: %v", overlay.ID, err)
		}
	}

	if got := string(mustReadFile(t, path)); got != featureTable {
		t.Fatalf("removal left\n%s", got)
	}
}

func TestInsertRowErrors(t *testing.T) {
	t.Parallel()

	row := "| Cache | done |"

	tests := []struct {
		name, file, table, content, want string
	}{
		{"two lines", "F.md", featureTable, row + "\n" + row, "one Markdown table row"},
		{"no closing pipe", "F.md", featureTable, "| Cache | done", "one Markdown table row"},
		{"escaped closing pipe", "F.md", featureTable, `| Cache | done \|`, "one Markdown table row"},
		{"empty", "F.md", featureTable, "", "one Markdown table row"},
		{"anchor away from the table", "F.md", "| A |\n| --- |\n\n<!-- smokeforge:anchor features -->\n", row, "directly below"},
		{"anchor on the first line", "F.md", "<!-- smokeforge:anchor features -->\n", row, "directly below"},
		{"missing anchor", "F.md", "| A |\n| --- |\n", row, "exactly once"},
		{"not Markdown", "F.yaml", featureTable, row, "Markdown file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := insertRow(insertRequest{
				file: tt.file, content: tt.table, anchor: "features", marker: "cache:redis", block: tt.content,
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestRemoveRowRejectsDuplicateMarker(t *testing.T) {
	t.Parallel()

	line := "| Cache <!-- smokeforge:row cache --> |\n"
	if _, err := removeRow(line+line, "cache"); err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("error = %v, want duplicate marker error", err)
	}
}

func writeText(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
