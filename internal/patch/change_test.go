package patch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/render"
)

// applyOps applies one overlay per op list to a project holding a single file,
// and returns the project root and what each overlay recorded. The records take
// a round trip through JSON, as they do in project state.
func applyOps(t *testing.T, file, content string, overlays ...[]Op) (string, [][]Change) {
	t.Helper()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	recorded := make([][]Change, 0, len(overlays))

	for _, ops := range overlays {
		applied, err := Apply(t.Context(), &Overlay{ID: "test", Ops: ops}, ApplyOptions{
			Root: root, OverlayDir: t.TempDir(), Renderer: render.New("app", nil),
		})
		if err != nil {
			t.Fatalf("apply: %v", err)
		}

		data, err := json.Marshal(applied.Changes)
		if err != nil {
			t.Fatal(err)
		}

		var changes []Change
		if err := json.Unmarshal(data, &changes); err != nil {
			t.Fatal(err)
		}

		recorded = append(recorded, changes)
	}

	return root, recorded
}

// reverse reverses the overlays at the given indexes and returns the file.
func reverse(t *testing.T, root, file string, applied [][]Change, remove ...int) string {
	t.Helper()

	files, err := ReverseChanges(root, applied, remove)
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}

	if content, ok := files[file]; ok {
		return string(content)
	}

	return string(mustReadFile(t, filepath.Join(root, file)))
}

func jsonOp(operation, path string, value any) Op {
	return Op{PatchJSON: &JSONPatch{File: "f.json", Op: operation, Path: path, Value: value}}
}

func goDep(module, version string) Op {
	return Op{AddDependency: &Dependency{File: "go.mod", Module: module, Version: version}}
}

func TestReverseRestoresPriorValues(t *testing.T) {
	t.Parallel()

	yamlOp := func(operation, path string, value any) Op {
		return Op{PatchYAML: &YAMLPatch{File: "f.yaml", Op: operation, Path: path, Value: value}}
	}
	tomlOp := func(operation, path string, value any) Op {
		return Op{PatchTOML: &TOMLPatch{File: "f.toml", Op: operation, Path: path, Value: value}}
	}

	const (
		jsonDoc = `{"a":{"n":1,"f":2.5,"s":"x && y"},"list":["one"],"nothing":null}`
		yamlDoc = "# kept\na:\n  n: 1 # why\n  s: x\nlist:\n  - one\n"
		tomlDoc = "list = ['one']\n\n[a]\nf = 2.0\nn = 1\nwhen = 2026-01-02T03:04:05Z\n"
	)

	tests := []struct {
		name, file, content string
		ops                 []Op
	}{
		{name: "json set new key", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("set", "a.new", "v")}},
		{name: "json set over a value", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("set", "a.f", 7)}},
		{name: "json set over null", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("set", "nothing", 7)}},
		{name: "json set creates parents", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("set", "b.c.d", true)}},
		{name: "json set object", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("set", "a", map[string]any{"n": 1, "z": map[string]any{"y": 2}})}},
		{name: "json merge", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("merge", "a", map[string]any{"n": 9, "z": map[string]any{"y": 2}})}},
		{name: "json append", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("append", "list", "one"), jsonOp("append", "list", map[string]any{"k": 1})}},
		{name: "json delete", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("delete", "a", nil)}},
		{name: "json same key twice", file: "f.json", content: jsonDoc, ops: []Op{jsonOp("set", "a.n", 2), jsonOp("set", "a.n", 3)}},
		{name: "yaml set and merge", file: "f.yaml", content: yamlDoc, ops: []Op{yamlOp("set", "a.s", "y"), yamlOp("merge", "a", map[string]any{"z": 1}), yamlOp("set", "p.q", 1)}},
		{name: "yaml append and delete", file: "f.yaml", content: yamlDoc, ops: []Op{yamlOp("append", "list", "two"), yamlOp("delete", "a.s", nil)}},
		{name: "toml set and merge", file: "f.toml", content: tomlDoc, ops: []Op{tomlOp("set", "a.f", 3), tomlOp("merge", "a", map[string]any{"n": 5, "m": 6}), tomlOp("set", "p.q", 1)}},
		{name: "toml append and delete", file: "f.toml", content: tomlDoc, ops: []Op{tomlOp("append", "list", "two"), tomlOp("delete", "a.f", nil)}},
		{
			name: "cargo", file: "Cargo.toml", content: "[package]\nname = 'x'\n",
			ops: []Op{{AddDependency: &Dependency{File: "Cargo.toml", Module: "sqlx", Version: "0.8", Features: []string{"postgres"}}}},
		},
		{
			name: "npm", file: "package.json", content: `{"name":"x"}`,
			ops: []Op{{AddDependency: &Dependency{File: "package.json", Module: "@a/b.c", Version: "1.0.0"}}},
		},
		{
			name: "python", file: "pyproject.toml", content: "[project]\nname = 'x'\ndependencies = ['a==1']\n",
			ops: []Op{{AddDependency: &Dependency{File: "pyproject.toml", Module: "b", Version: "2"}}},
		},
		{name: "go", file: "go.mod", content: "module x\n\ngo 1.26\n\nrequire example.com/a v1.0.0\n", ops: []Op{goDep("example.com/b", "v1.2.3")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root, applied := applyOps(t, tt.file, tt.content, tt.ops)
			if len(applied[0]) == 0 {
				t.Fatal("nothing was recorded")
			}

			got := reverse(t, root, tt.file, applied, 0)

			want, err := parseDocument(tt.file, []byte(tt.content))
			if err != nil {
				t.Fatal(err)
			}

			have, err := parseDocument(tt.file, []byte(got))
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(have.plain(), want.plain()) {
				t.Errorf("after reversal:\n%s\nwant the values of:\n%s", got, tt.content)
			}
		})
	}
}

func TestReverseKeepsWhatIsNotItsOwn(t *testing.T) {
	t.Parallel()

	const goMod = "module x\n\ngo 1.26\n"

	t.Run("dependency that was there before", func(t *testing.T) {
		t.Parallel()

		root, applied := applyOps(t, "go.mod", goMod+"\nrequire example.com/a v1.0.0\n", []Op{goDep("example.com/a", "v1.0.0")})
		if got := reverse(t, root, "go.mod", applied, 0); !strings.Contains(got, "example.com/a v1.0.0") {
			t.Errorf("the project's own dependency was removed:\n%s", got)
		}
	})

	t.Run("shared dependency goes with its last owner", func(t *testing.T) {
		t.Parallel()

		ops := []Op{goDep("example.com/a", "v1.0.0")}
		root, applied := applyOps(t, "go.mod", goMod, ops, ops)

		if got := reverse(t, root, "go.mod", applied, 0); !strings.Contains(got, "example.com/a") {
			t.Fatalf("removed while another overlay uses it:\n%s", got)
		}

		if got := reverse(t, root, "go.mod", applied[1:], 0); strings.Contains(got, "example.com/a") {
			t.Errorf("left behind after its last owner:\n%s", got)
		}
	})

	t.Run("value a later overlay replaced", func(t *testing.T) {
		t.Parallel()

		root, applied := applyOps(t, "f.json", `{"a":0}`, []Op{jsonOp("set", "a", 1)}, []Op{jsonOp("set", "a", 2)})
		if got := reverse(t, root, "f.json", applied, 0); !strings.Contains(got, `"a": 2`) {
			t.Fatalf("later value lost:\n%s", got)
		}

		if got := reverse(t, root, "f.json", applied[1:], 0); !strings.Contains(got, `"a": 0`) {
			t.Errorf("original value not restored:\n%s", got)
		}
	})

	t.Run("parent object that another overlay still uses", func(t *testing.T) {
		t.Parallel()

		root, applied := applyOps(t, "f.json", `{"z":0}`, []Op{jsonOp("set", "p.a", 1)}, []Op{jsonOp("set", "p.b", 2)})
		first := reverse(t, root, "f.json", applied, 0)

		if err := os.WriteFile(filepath.Join(root, "f.json"), []byte(first), 0o600); err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(first, `"b": 2`) || strings.Contains(first, `"a"`) {
			t.Fatalf("after the first removal:\n%s", first)
		}

		if got := reverse(t, root, "f.json", applied[1:], 0); strings.Contains(got, `"p"`) {
			t.Errorf("an empty parent was left behind:\n%s", got)
		}
	})
}

func TestReverseRefusesWhatItCannotRestore(t *testing.T) {
	t.Parallel()

	t.Run("value changed by hand", func(t *testing.T) {
		t.Parallel()

		root, applied := applyOps(t, "go.mod", "module x\n\ngo 1.26\n", []Op{goDep("example.com/a", "v1.0.0")})
		edited := strings.Replace(string(mustReadFile(t, filepath.Join(root, "go.mod"))), "v1.0.0", "v1.1.0", 1)

		if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(edited), 0o600); err != nil {
			t.Fatal(err)
		}

		_, err := ReverseChanges(root, applied, []int{0})
		if err == nil {
			t.Fatal("reversed a value that was changed by hand")
		}

		for _, want := range []string{"go.mod", "example.com/a", "v1.0.0", "v1.1.0"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not name %q", err, want)
			}
		}
	})

	t.Run("object replaced by hand", func(t *testing.T) {
		t.Parallel()

		root, applied := applyOps(t, "f.json", `{}`, []Op{jsonOp("set", "a.b", 1)})
		if err := os.WriteFile(filepath.Join(root, "f.json"), []byte(`{"a":"mine"}`), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := ReverseChanges(root, applied, []int{0}); err == nil {
			t.Fatal("ignored a replaced parent object")
		}
	})

	t.Run("list a remaining overlay extended", func(t *testing.T) {
		t.Parallel()

		root, applied := applyOps(t, "f.json", `{}`, []Op{jsonOp("set", "l", []any{"a"})}, []Op{jsonOp("append", "l", "b")})
		if _, err := ReverseChanges(root, applied, []int{0}); err == nil {
			t.Fatal("removed a list that another overlay extended")
		}

		if got := reverse(t, root, "f.json", applied, 0, 1); strings.Contains(got, `"l"`) {
			t.Errorf("removing both left the list:\n%s", got)
		}
	})
}

func TestReverseAcceptsDependencyThatIsGone(t *testing.T) {
	t.Parallel()

	const tidied = "module x\n\ngo 1.26\n"

	root, applied := applyOps(t, "go.mod", tidied, []Op{goDep("example.com/a", "v1.0.0")})
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(tidied), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := reverse(t, root, "go.mod", applied, 0); got != tidied {
		t.Errorf("go.mod changed:\n%s", got)
	}
}

func TestReverseKeepsYAMLComments(t *testing.T) {
	t.Parallel()

	const content = "# header\na: 1 # why\n"

	root, applied := applyOps(t, "f.yaml", content, []Op{{PatchYAML: &YAMLPatch{File: "f.yaml", Op: "set", Path: "b", Value: 2}}})
	if got := reverse(t, root, "f.yaml", applied, 0); got != content {
		t.Errorf("got:\n%s\nwant:\n%s", got, content)
	}
}

func TestApplyRefusesValueItCannotRecord(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.toml"), []byte("when = 2026-01-02\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	overlay := &Overlay{ID: "test", Ops: []Op{{PatchTOML: &TOMLPatch{File: "f.toml", Op: "set", Path: "when", Value: "x"}}}}

	_, err := Apply(t.Context(), overlay, ApplyOptions{Root: root, OverlayDir: t.TempDir(), Renderer: render.New("app", nil)})
	if err == nil || !strings.Contains(err.Error(), "cannot be recorded") {
		t.Fatalf("error = %v, want one about recording", err)
	}
}
