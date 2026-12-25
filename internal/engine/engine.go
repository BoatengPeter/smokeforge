// Package engine renders a resolved plan into a staged project tree and
// commits it atomically.
package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BoatengPeter/smokeforge/internal/patch"
	"github.com/BoatengPeter/smokeforge/internal/project"
	"github.com/BoatengPeter/smokeforge/internal/registry"
	"github.com/BoatengPeter/smokeforge/internal/render"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
)

// Request configures one project generation.
type Request struct {
	Registry    *registry.Result
	Plan        *resolve.Plan
	Target      string
	NoGit       bool
	DryRun      bool
	KeepStaging bool
	Progress    func(stage string)
}

// Result reports the committed project and its recorded state.
type Result struct {
	Target  string
	DryRun  bool
	Files   []string
	State   *project.State
	Lock    *project.Lock
	Staging string
}

// Generate renders the plan into a staging directory and moves it into place
// only after every operation succeeds.
func Generate(ctx context.Context, req Request) (result *Result, err error) {
	if err := validateRequest(ctx, req); err != nil {
		return nil, err
	}

	target, err := filepath.Abs(req.Target)
	if err != nil {
		return nil, fmt.Errorf("resolve target path: %w", err)
	}

	if err := ensureTargetAvailable(target); err != nil {
		return nil, err
	}

	staging, err := prepareStaging(target)
	if err != nil {
		return nil, err
	}

	committed := false

	defer func() {
		if committed {
			return
		}

		if req.KeepStaging {
			if err != nil {
				err = fmt.Errorf("%w (staging retained at %s)", err, staging)
			}

			return
		}

		_ = os.RemoveAll(staging)
	}()

	result, err = buildProject(ctx, req, staging)
	if err != nil {
		return nil, err
	}

	result.Target = target

	if req.DryRun {
		committed = true

		if !req.KeepStaging {
			_ = os.RemoveAll(staging)
		}

		return result, nil
	}

	if err := commitProject(staging, target); err != nil {
		req.KeepStaging = true

		return nil, err
	}

	committed = true

	report(req, "project created")

	return result, nil
}

func prepareStaging(target string) (string, error) {
	parent := filepath.Dir(target)

	//nolint:gosec // generated project parents must be traversable by the user.
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("create target parent: %w", err)
	}

	staging, err := os.MkdirTemp(parent, ".smokeforge-staging-*")
	if err != nil {
		return "", fmt.Errorf("create staging directory: %w", err)
	}

	return staging, nil
}

func buildProject(ctx context.Context, req Request, staging string) (*Result, error) {
	report(req, "rendering base templates")

	builds, err := buildTargets(ctx, req, staging)
	if err != nil {
		return nil, err
	}

	return finalizeProject(ctx, req, staging, builds)
}

func buildTargets(ctx context.Context, req Request, staging string) ([]targetBuild, error) {
	targets := generationTargets(req.Plan)
	builds := make([]targetBuild, 0, len(targets))

	for _, target := range targets {
		build, err := buildTarget(ctx, req, staging, target)
		if err != nil {
			return nil, err
		}

		builds = append(builds, build)
	}

	if err := applyProjectInserts(ctx, req, staging, builds); err != nil {
		return nil, err
	}

	return builds, nil
}

// applyProjectInserts lets the overlays of each app edit files at the workspace
// root. It runs last, because the root template and its overlays write those
// files and their anchors.
func applyProjectInserts(ctx context.Context, req Request, staging string, builds []targetBuild) error {
	for _, build := range builds {
		if build.plan.Path == "." {
			continue
		}

		renderer := render.New(req.Plan.Name, build.plan.Variables).ForTarget(build.plan.Path)

		for index, overlay := range build.plan.Overlays {
			applied, err := patch.ApplyProject(ctx, overlay.Overlay, patch.ApplyOptions{
				Root:       staging,
				OverlayDir: overlay.Dir,
				TargetPath: build.plan.Path,
				Renderer:   renderer,
			})
			if err != nil {
				return fmt.Errorf("edit project root for %q: %w", build.plan.Path, err)
			}

			application := &build.applications[index]
			application.ProjectFiles = applied.Files
			application.Blocks = append(application.Blocks, applied.Blocks...)
			application.Markers = append(application.Markers, applied.Markers...)
		}
	}

	return nil
}

func buildTarget(
	ctx context.Context,
	req Request,
	staging string,
	target resolve.TargetPlan,
) (targetBuild, error) {
	targetDir := filepath.Join(staging, filepath.FromSlash(target.Path))

	//nolint:gosec // generated project paths are validated before rendering.
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return targetBuild{}, fmt.Errorf("create target directory %q: %w", target.Path, err)
	}

	targetRoot, err := os.OpenRoot(targetDir)
	if err != nil {
		return targetBuild{}, fmt.Errorf("open target root %q: %w", target.Path, err)
	}

	defer func() { _ = targetRoot.Close() }()

	targetRenderer := render.New(req.Plan.Name, target.Variables).ForTarget(target.Path)

	if _, err := renderBase(ctx, targetRoot, target, targetRenderer); err != nil {
		return targetBuild{}, err
	}

	report(req, "applying feature overlays")

	applications, envEntries, err := applyOverlayPlans(ctx, targetDir, target.Path, target.Overlays, targetRenderer)
	if err != nil {
		return targetBuild{}, err
	}

	report(req, "writing environment files")

	if err := writeEnvFiles(targetRoot, envEntries); err != nil {
		return targetBuild{}, err
	}

	if err := targetRoot.Close(); err != nil {
		return targetBuild{}, fmt.Errorf("close target root %q: %w", target.Path, err)
	}

	return targetBuild{
		plan:         target,
		dir:          targetDir,
		applications: applications,
	}, nil
}

func finalizeProject(
	ctx context.Context,
	req Request,
	staging string,
	builds []targetBuild,
) (*Result, error) {
	report(req, "writing architecture map")

	if err := writeArchitecture(staging, req.Plan, req.Registry.Manifest); err != nil {
		return nil, err
	}

	report(req, "writing project state")

	state, lock, err := buildState(req, staging, builds)
	if err != nil {
		return nil, err
	}

	if err := project.WriteState(staging, state, lock); err != nil {
		return nil, err
	}

	if !req.NoGit {
		report(req, "initializing git repository")

		if err := initGit(ctx, staging); err != nil {
			return nil, err
		}
	}

	files, err := listFiles(staging)
	if err != nil {
		return nil, err
	}

	return &Result{
		DryRun:  req.DryRun,
		Files:   files,
		State:   state,
		Lock:    lock,
		Staging: staging,
	}, nil
}

func generationTargets(plan *resolve.Plan) []resolve.TargetPlan {
	targets := make([]resolve.TargetPlan, 0, len(plan.Targets)+1)

	if len(plan.Targets) > 0 {
		targets = append(targets, plan.Targets...)
	} else {
		targets = append(targets, plan.Target)
	}

	// Root overlays can aggregate files emitted by target overlays, so apply
	// them after the per-target builds.
	if plan.Root != nil {
		targets = append(targets, *plan.Root)
	}

	return targets
}

func commitProject(staging, target string) error {
	//nolint:gosec // generated projects must be readable by their owner and tools.
	if err := os.Chmod(staging, 0o755); err != nil {
		return fmt.Errorf("set project permissions: %w", err)
	}

	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace empty target: %w", err)
	}

	if err := os.Rename(staging, target); err != nil {
		return fmt.Errorf("commit project: %w", err)
	}

	return nil
}

func validateRequest(ctx context.Context, req Request) error {
	if ctx == nil {
		return errors.New("generate: context is required")
	}

	if req.Registry == nil || req.Registry.Manifest == nil {
		return errors.New("generate: registry is required")
	}

	if req.Plan == nil {
		return errors.New("generate: plan is required")
	}

	if req.Target == "" {
		return errors.New("generate: target is required")
	}

	seen := make(map[string]bool)

	for _, target := range generationTargets(req.Plan) {
		if target.Path == "" {
			return errors.New("generate: target path is required")
		}

		if seen[target.Path] {
			return fmt.Errorf("generate: duplicate target path %q", target.Path)
		}

		seen[target.Path] = true

		if target.TemplateDir == "" {
			return fmt.Errorf("generate: template directory is required for target %q", target.Path)
		}
	}

	return nil
}

// CheckTarget reports whether a project can be created at target, so callers can
// fail before asking questions.
func CheckTarget(target string) error {
	return ensureTargetAvailable(target)
}

func ensureTargetAvailable(target string) error {
	info, err := os.Stat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("stat target %q: %w", target, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("target %q is not a directory", target)
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return fmt.Errorf("read target %q: %w", target, err)
	}

	if len(entries) > 0 {
		return fmt.Errorf("target %q is not empty; choose another directory", target)
	}

	return nil
}

func report(req Request, stage string) {
	if req.Progress != nil {
		req.Progress(stage)
	}
}
