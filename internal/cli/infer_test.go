package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoatengPeter/smokeforge/internal/project"
)

const inferManifestYAML = `schemaVersion: 1
name: infer-registry
kinds:
  backend: {max: 1}
  frontend: {max: 1}
  fullstack: {max: 1}
stacks:
  - {id: test/plain, kind: backend, name: Plain, template: templates/plain, variables: [x]}
  - {id: web/a, kind: frontend, name: Web A, template: templates/a, variables: [x]}
  - {id: web/b, kind: frontend, name: Web B, template: templates/b, variables: [x]}
  - {id: workspace/fullstack, kind: fullstack, name: Workspace, template: templates/ws, variables: [x]}
presets:
  - {id: shared, name: Shared, kinds: [backend, frontend], features: []}
  - {id: web, name: Web, kinds: [frontend], features: []}
  - {id: web-a, name: Web A only, kinds: [frontend], stacks: [web/a], features: []}
  - {id: api-web, name: API and web, kinds: [fullstack], features: []}
features: []
`

func TestNewInfersKindStackAndNameFromPreset(t *testing.T) {
	t.Parallel()

	registryDir := writeGenerationRegistry(t)
	target := filepath.Join(t.TempDir(), "kitchenDrop")

	if _, _, err := executeCommand(
		t,
		"new", target,
		"--registry", registryDir,
		"--preset", "logging-only",
		"--var", "module_path=example.com/kitchen",
		"--no-input",
		"--no-git",
	); err != nil {
		t.Fatalf("execute: %v", err)
	}

	state, err := project.LoadState(target)
	if err != nil {
		t.Fatalf("load state: %v", err)
	}

	if state.Name != "kitchenDrop" || state.Kind != "backend" || state.Targets[0].Stack != "test/plain" {
		t.Fatalf("state = name %q kind %q stack %q", state.Name, state.Kind, state.Targets[0].Stack)
	}
}

func TestNewPresetInferenceErrors(t *testing.T) {
	t.Parallel()

	registryDir := t.TempDir()
	writeTestFile(t, filepath.Join(registryDir, "manifest.yaml"), inferManifestYAML)

	tests := []struct {
		name  string
		args  []string
		wants []string
	}{
		{
			name:  "preset spans kinds",
			args:  []string{"--preset", "shared"},
			wants: []string{"--kind", `"shared"`, "backend, frontend"},
		},
		{
			name:  "preset kind has several stacks",
			args:  []string{"--preset", "web"},
			wants: []string{"--stack", `"web"`, "web/a, web/b"},
		},
		{
			name:  "explicit kind has several stacks",
			args:  []string{"--kind", "frontend", "--preset", "web"},
			wants: []string{"--stack", "web/a, web/b"},
		},
		{
			name:  "fullstack preset needs a backend",
			args:  []string{"--preset", "api-web"},
			wants: []string{"--backend"},
		},
		{
			name:  "no target directory and no name",
			args:  []string{"--preset", "web-a"},
			wants: []string{"--name"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			args := []string{"new"}
			if tt.name != "no target directory and no name" {
				args = append(args, filepath.Join(t.TempDir(), "app"))
			}

			args = append(args, tt.args...)
			args = append(args, "--registry", registryDir, "--no-input", "--no-git", "--dry-run")

			_, _, err := executeCommand(t, args...)
			if err == nil {
				t.Fatal("expected error")
			}

			for _, want := range tt.wants {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestDefaultProjectName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		dir  string
		want string
	}{
		{dir: "", want: ""},
		{dir: "kitchenDrop", want: "kitchenDrop"},
		{dir: filepath.Join("apps", "my-saas"), want: "my-saas"},
		{dir: "my app!", want: "my-app"},
		{dir: "_scratch", want: "scratch"},
	}

	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			t.Parallel()

			if got := defaultProjectName(tt.dir); got != tt.want {
				t.Fatalf("defaultProjectName(%q) = %q, want %q", tt.dir, got, tt.want)
			}
		})
	}
}
