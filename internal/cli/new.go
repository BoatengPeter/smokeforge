package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BoatengPeter/smokeforge/internal/engine"
	"github.com/BoatengPeter/smokeforge/internal/manifest"
	"github.com/BoatengPeter/smokeforge/internal/registry"
	"github.com/BoatengPeter/smokeforge/internal/render"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
	"github.com/BoatengPeter/smokeforge/internal/tui"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var errProjectAborted = errors.New("project creation aborted")

const (
	fullstackKind = "fullstack"
	mobileKind    = "mobile"
	workspaceKind = "workspace"
)

type newOptions struct {
	kind        string
	stack       string
	backend     string
	frontend    string
	desktop     string
	mobiles     []string
	name        string
	preset      string
	features    []string
	variables   []string
	noInput     bool
	noGit       bool
	dryRun      bool
	keepStaging bool
}

func newNewCmd(opts *options) *cobra.Command {
	newOpts := &newOptions{}

	cmd := &cobra.Command{
		Use:   "new [dir]",
		Short: "Create a project from the template registry",
		Long: `Create a project from the official registry.

Presets (registry manifest; the kind and stack are inferred when a preset
allows only one, and the project name defaults to the target directory):
  fullstack      Next.js with Postgres, Better Auth, Zustand, and TanStack Query (kind frontend, default)
  frontend       Next.js base app without backend or client state (kind frontend)
  fullstack-api  Go or Rust API + Next.js BFF with Postgres/JWT, Docker, and CI (kind fullstack, default; needs --backend)
  mobile-api     API with Postgres/JWT plus Android/iOS clients (kind mobile or fullstack)
  workspace-api  API with Postgres/JWT, CI, and any web/desktop/mobile client (kind workspace)
  mobile         Android Compose or iOS SwiftUI client (kind mobile; needs --stack)
  desktop        Electron + React with SQLite, TanStack Query, and Zustand (kind desktop)
  desktop-egui   Rust egui local-first desktop app (kind desktop)
  desktop-gpui   GPUI desktop app (kind desktop)
  api            Backend API with Postgres and JWT (kind backend, default; needs --stack)
  api-custom     Backend API where you choose every feature (kind backend; needs --stack)

Required companions are added automatically: auth adds database, and CI adds
E2E on Next.js and Electron. Use --feature to select individual features instead of a preset.`,
		Example: `  smokeforge new my-app
  smokeforge new my-app --preset frontend
  smokeforge new my-saas --preset fullstack
  smokeforge new my-saas --kind fullstack --backend go/gin-layered --frontend next
  smokeforge new my-saas --kind fullstack --backend rust/axum --frontend next
  smokeforge new my-saas --kind fullstack --backend go/gin-layered --frontend next --desktop electron
  smokeforge new my-saas --kind fullstack --backend rust/axum --frontend next --desktop egui
  smokeforge new my-saas --kind fullstack --backend go/gin-layered --mobile android/compose --mobile ios/swiftui
  smokeforge new my-product --kind workspace --backend go/gin-layered --frontend next --desktop electron --mobile android/compose --mobile ios/swiftui
  smokeforge new my-ios --kind mobile --stack ios/swiftui
  smokeforge new my-ios --kind mobile --stack ios/swiftui --backend go/gin-layered
  smokeforge new my-app --kind desktop --stack desktop/electron
  smokeforge new my-app --kind desktop --stack desktop/egui --preset desktop-egui
  smokeforge new my-api --kind backend --preset api
  smokeforge new my-app --kind mobile --stack android/compose
  smokeforge new my-api --kind backend --preset api-custom --feature database:postgres --feature auth:jwt
  smokeforge new my-app --preset frontend --feature docker --feature ci:github
  smokeforge new my-app --registry ./smokeforge-registry --tag v0.1.0`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := ""
			if len(args) == 1 {
				dir = args[0]
			}

			return runNew(cmd, opts, newOpts, dir)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&newOpts.kind, "kind", "", "project kind (backend, frontend, fullstack, workspace, mobile, desktop)")
	flags.StringVar(&newOpts.stack, "stack", "", "stack ID")
	flags.StringVar(&newOpts.backend, "backend", "", "backend stack ID for fullstack, workspace, or mobile+API projects")
	flags.StringVar(&newOpts.frontend, "frontend", "", "frontend stack ID for fullstack or workspace projects (use next to include web)")
	flags.StringVar(&newOpts.desktop, "desktop", "", "optional desktop stack for fullstack or workspace projects (electron, egui, or gpui)")
	flags.StringArrayVar(&newOpts.mobiles, "mobile", nil, "optional mobile stack for fullstack or workspace projects (repeatable: android/compose, ios/swiftui)")
	flags.StringVar(&newOpts.name, "name", "", "project name")
	flags.StringVar(&newOpts.preset, "preset", "", "feature preset")
	flags.StringArrayVar(&newOpts.features, "feature", nil, "feature selection (repeatable, id[:variant])")
	flags.StringArrayVar(&newOpts.variables, "var", nil, "template variable (repeatable, key=value)")
	flags.BoolVar(&newOpts.noInput, "no-input", false, "never prompt")
	flags.BoolVar(&newOpts.noGit, "no-git", false, "do not initialize a git repository")
	flags.BoolVar(&newOpts.dryRun, "dry-run", false, "render and validate without writing the project")
	flags.BoolVar(&newOpts.keepStaging, "keep-staging", false, "retain the staging directory after failure")

	return cmd
}

type newExecution struct {
	cmd      *cobra.Command
	opts     *options
	newOpts  *newOptions
	dir      string
	registry *registry.Result
	plan     *resolve.Plan
}

func runNew(cmd *cobra.Command, opts *options, newOpts *newOptions, dir string) error {
	if dir != "" {
		if err := engine.CheckTarget(dir); err != nil {
			return err
		}
	}

	registryResult, err := loadRegistry(cmd.Context(), opts)
	if err != nil {
		return err
	}

	selection, err := collectSelection(cmd, opts, newOpts, registryResult, dir)
	if err != nil {
		return handleAbort(opts.out, err)
	}

	if dir == "" {
		dir = render.Slug(selection.Name)
	}

	plan, err := resolve.Resolve(registryResult.Manifest, registryResult.Dir, selection)
	if err != nil {
		return err
	}

	if err := printSummary(opts.out, plan, dir, registryResult.Tag); err != nil {
		return err
	}

	if err := confirmIfInteractive(cmd, opts, newOpts); err != nil {
		return handleAbort(opts.out, err)
	}

	execution := newExecution{
		cmd:      cmd,
		opts:     opts,
		newOpts:  newOpts,
		dir:      dir,
		registry: registryResult,
		plan:     plan,
	}

	return execution.generate()
}

func handleAbort(out io.Writer, err error) error {
	if errors.Is(err, errProjectAborted) {
		return writef(out, "%s\n", tui.Muted("Aborted. Nothing was created."))
	}

	return err
}

func printSummary(out io.Writer, plan *resolve.Plan, dir, tag string) error {
	_, err := fmt.Fprintln(out, tui.Box("Project summary", summaryLines(plan, dir, tag)))

	return err
}

func confirmIfInteractive(cmd *cobra.Command, opts *options, newOpts *newOptions) error {
	if !isInteractive(cmd, newOpts) {
		return nil
	}

	return confirmationError(confirmGeneration(cmd, opts))
}

// confirmationError turns a declined or cancelled confirmation into an abort, so
// nothing is created.
func confirmationError(confirmed bool, err error) error {
	if errors.Is(err, huh.ErrUserAborted) || (err == nil && !confirmed) {
		return errProjectAborted
	}

	return err
}

func (e newExecution) generate() error {
	if _, err := fmt.Fprintln(e.opts.out, tui.Title("Generating project")); err != nil {
		return err
	}

	result, err := engine.Generate(e.cmd.Context(), engine.Request{
		Registry:    e.registry,
		Plan:        e.plan,
		Target:      e.dir,
		NoGit:       e.newOpts.noGit,
		DryRun:      e.newOpts.dryRun,
		KeepStaging: e.newOpts.keepStaging,
		Progress: func(stage string) {
			_, _ = fmt.Fprintln(e.opts.out, tui.Step(stage))
		},
	})
	if err != nil {
		return err
	}

	if result.DryRun {
		return printDryRun(e.opts.out, result)
	}

	return printSuccess(
		e.opts.out,
		result,
		e.newOpts.noGit,
		e.plan,
		isDockerInstalled(),
	)
}

func collectSelection(
	cmd *cobra.Command,
	opts *options,
	newOpts *newOptions,
	registryResult *registry.Result,
	dir string,
) (resolve.Selection, error) {
	variables, err := parseVariables(newOpts.variables)
	if err != nil {
		return resolve.Selection{}, err
	}

	selection := resolve.Selection{
		Kind:      newOpts.kind,
		Stack:     newOpts.stack,
		Backend:   newOpts.backend,
		Frontend:  newOpts.frontend,
		Desktop:   newOpts.desktop,
		Mobiles:   append([]string{}, newOpts.mobiles...),
		Name:      newOpts.name,
		Preset:    newOpts.preset,
		Features:  append([]string{}, newOpts.features...),
		Variables: variables,
	}

	if strings.TrimSpace(selection.Name) == "" {
		selection.Name = defaultProjectName(dir)
	}

	if err := unknownPresetError(selection, registryResult.Manifest); err != nil {
		return resolve.Selection{}, err
	}

	selection = inferKindFromStack(selection, registryResult.Manifest)
	selection = inferFromPreset(selection, registryResult.Manifest)

	if isInteractive(cmd, newOpts) {
		wizardSelection, err := runWizard(cmd, opts, registryResult, selection, dir, newOpts.name != "")
		if err != nil {
			return resolve.Selection{}, err
		}

		selection = wizardSelection
	} else {
		if err := presetAmbiguityError(selection, registryResult.Manifest); err != nil {
			return resolve.Selection{}, err
		}

		selection = withDefaultPreset(selection, registryResult.Manifest)
	}

	if err := validateSelection(&selection); err != nil {
		return resolve.Selection{}, err
	}

	return selection, nil
}

//nolint:gocyclo // Validation covers each supported project shape in one place.
func validateSelection(selection *resolve.Selection) error {
	if strings.TrimSpace(selection.Kind) == "" {
		return errors.New("kind is required (use --kind)")
	}

	if selection.Kind != fullstackKind && selection.Kind != workspaceKind && strings.TrimSpace(selection.Desktop) != "" {
		return errors.New("--desktop is only valid with --kind fullstack or --kind workspace")
	}

	if selection.Kind == mobileKind && len(selection.Mobiles) > 0 {
		return errors.New("--mobile is not valid with --kind mobile; use --stack")
	}

	if selection.Kind == mobileKind && strings.TrimSpace(selection.Frontend) != "" {
		return errors.New("--frontend is only valid with --kind fullstack or --kind workspace")
	}

	if selection.Kind != fullstackKind && selection.Kind != workspaceKind && len(selection.Mobiles) > 0 {
		return errors.New("--mobile is only valid with --kind fullstack or --kind workspace")
	}

	if selection.Kind == workspaceKind {
		if strings.TrimSpace(selection.Stack) != "" {
			return errors.New("--stack is not valid with --kind workspace; use --backend")
		}

		return validateProjectName(selection)
	}

	if selection.Kind != fullstackKind {
		if strings.TrimSpace(selection.Stack) == "" {
			return errors.New("stack is required (use --stack)")
		}

		return validateProjectName(selection)
	}

	if strings.TrimSpace(selection.Backend) == "" && strings.TrimSpace(selection.Stack) != "" {
		selection.Backend = selection.Stack
	}

	if strings.TrimSpace(selection.Backend) == "" {
		return errors.New("backend stack is required for fullstack (use --backend)")
	}

	return validateProjectName(selection)
}

func validateProjectName(selection *resolve.Selection) error {
	if strings.TrimSpace(selection.Name) == "" {
		return errors.New("project name is required (use --name or pass a target directory)")
	}

	if err := resolve.ValidateProjectName(selection.Name); err != nil {
		return fmt.Errorf("invalid --name: %w", err)
	}

	return nil
}

func runWizard(
	cmd *cobra.Command,
	opts *options,
	registryResult *registry.Result,
	selection resolve.Selection,
	dir string,
	nameGiven bool,
) (resolve.Selection, error) {
	wizard := &tui.Wizard{
		NameGiven: nameGiven,
		CheckName: func(name string) error {
			if dir != "" {
				return nil
			}

			return engine.CheckTarget(render.Slug(name))
		},
		Manifest:    registryResult.Manifest,
		RegistryDir: registryResult.Dir,
		In:          cmd.InOrStdin(),
		Out:         opts.out,
		Result: tui.WizardResult{
			Kind:      selection.Kind,
			Stack:     selection.Stack,
			Backend:   selection.Backend,
			Frontend:  selection.Frontend,
			Desktop:   selection.Desktop,
			Mobiles:   append([]string{}, selection.Mobiles...),
			Name:      selection.Name,
			Preset:    selection.Preset,
			Features:  selection.Features,
			Variables: selection.Variables,
		},
	}

	if err := wizard.Run(cmd.Context()); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return resolve.Selection{}, errProjectAborted
		}

		return resolve.Selection{}, err
	}

	return resolve.Selection{
		Kind:      wizard.Result.Kind,
		Stack:     wizard.Result.Stack,
		Backend:   wizard.Result.Backend,
		Frontend:  wizard.Result.Frontend,
		Desktop:   wizard.Result.Desktop,
		Mobiles:   append([]string{}, wizard.Result.Mobiles...),
		Name:      wizard.Result.Name,
		Preset:    wizard.Result.Preset,
		Features:  wizard.Result.Features,
		Variables: wizard.Result.Variables,
	}, nil
}

func withDefaultPreset(selection resolve.Selection, m *manifest.Manifest) resolve.Selection {
	if selection.Preset != "" || len(selection.Features) > 0 {
		return selection
	}

	switch {
	case selection.Kind == workspaceKind && strings.TrimSpace(selection.Backend) != "":
		selection.Preset = existingPresetID(m, "workspace-api")
	case selection.Kind == mobileKind && strings.TrimSpace(selection.Backend) != "":
		selection.Preset = existingPresetID(m, "mobile-api")
	case selection.Kind == fullstackKind:
		if strings.TrimSpace(selection.Frontend) != "" {
			selection.Preset = existingPresetID(m, "fullstack-api")
		} else if len(selection.Mobiles) > 0 {
			selection.Preset = existingPresetID(m, "mobile-api")
		}
	default:
		if preset := m.DefaultPresetForKind(selection.Kind); preset != nil {
			selection.Preset = preset.ID
		}
	}

	return selection
}

func existingPresetID(m *manifest.Manifest, id string) string {
	if m.FindPreset(id) == nil {
		return ""
	}

	return id
}

func parseVariables(values []string) (map[string]string, error) {
	variables := make(map[string]string, len(values))

	for _, raw := range values {
		key, value, found := strings.Cut(raw, "=")

		key = strings.TrimSpace(key)
		if !found || key == "" {
			return nil, fmt.Errorf("invalid --var %q: want key=value", raw)
		}

		if _, exists := variables[key]; exists {
			return nil, fmt.Errorf("duplicate variable %q", key)
		}

		variables[key] = value
	}

	return variables, nil
}

func featureSummary(targets ...resolve.TargetPlan) string {
	features := make([]string, 0)

	for _, target := range targets {
		for _, overlay := range target.Overlays {
			feature := overlay.FeatureID
			if overlay.VariantID != "" {
				feature += ":" + overlay.VariantID
			}

			if !slices.Contains(features, feature) {
				features = append(features, feature)
			}
		}
	}

	if len(features) == 0 {
		return "none"
	}

	return strings.Join(features, ", ")
}

func summaryLines(plan *resolve.Plan, dir, registryTag string) []string {
	if plan.Root != nil {
		return fullstackSummaryLines(plan, dir, registryTag)
	}

	return []string{
		tui.Field("Name", plan.Name),
		tui.Field("Kind", plan.Kind),
		tui.Field("Stack", plan.Target.Stack.Name+" ("+plan.Target.Stack.ID+")"),
		tui.Field("Features", featureSummary(plan.Target)),
		tui.Field("Target", dir),
		tui.Field("Registry", registryTag),
	}
}

func fullstackSummaryLines(plan *resolve.Plan, dir, registryTag string) []string {
	targets := make([]string, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		targets = append(targets, target.Path+" ("+target.Stack.ID+")")
	}

	lines := []string{
		tui.Field("Name", plan.Name),
		tui.Field("Kind", plan.Kind),
	}

	if plan.API != nil {
		lines = append(lines, tui.Field("API", plan.API.Stack.Name+" ("+plan.API.Stack.ID+")"))
	}

	return append(lines,
		tui.Field("Targets", strings.Join(targets, ", ")),
		tui.Field("Features", featureSummary(append(slices.Clone(plan.Targets), *plan.Root)...)),
		tui.Field("Target", dir),
		tui.Field("Registry", registryTag),
	)
}

func confirmGeneration(cmd *cobra.Command, opts *options) (bool, error) {
	confirmed := true

	form := huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("Create this project?").
			Value(&confirmed),
	)).
		WithTheme(huh.ThemeCharm()).
		WithInput(cmd.InOrStdin()).
		WithOutput(opts.out)

	if err := form.RunWithContext(cmd.Context()); err != nil {
		return false, fmt.Errorf("confirm generation: %w", err)
	}

	return confirmed, nil
}

func printDryRun(out io.Writer, result *engine.Result) error {
	lines := []string{
		tui.Field("Target", result.Target),
		tui.Field("Files", strconv.Itoa(len(result.Files))),
		tui.Field("Registry", result.Lock.Registry.Tag),
		"",
		tui.Muted("No files were written."),
	}

	_, err := fmt.Fprintln(out, tui.Box("Dry run complete", lines))

	return err
}

func printSuccess(
	out io.Writer,
	result *engine.Result,
	noGit bool,
	plan *resolve.Plan,
	dockerInstalled bool,
) error {
	lines := []string{
		tui.Field("Path", result.Target),
		tui.Field("Files", strconv.Itoa(len(result.Files))),
		tui.Field("Registry", result.Lock.Registry.Tag),
	}
	if !noGit {
		lines = append(lines, tui.Field("Git", "initialized"))
	}

	lines = append(lines, "", "")
	lines = append(lines, nextStepLines(plan, result.Target, dockerInstalled)...)

	_, err := fmt.Fprintln(out, tui.Box("Project created", lines))

	return err
}

// nextStepLines lists what to do in the new project: the commands of its stack,
// then the checklist to read before production.
func nextStepLines(plan *resolve.Plan, path string, dockerInstalled bool) []string {
	return append(stackNextSteps(plan, path, dockerInstalled), deploymentNextSteps(path)...)
}

// deploymentNextSteps points at the project's checklist, if it has one. Registries
// before v0.18.0 kept it in docs.
func deploymentNextSteps(path string) []string {
	for _, checklist := range []string{"DEPLOYMENT.md", "docs/DEPLOYMENT.md"} {
		if _, err := os.Stat(filepath.Join(path, filepath.FromSlash(checklist))); err == nil {
			return []string{"", "  Before production, read " + checklist}
		}
	}

	return nil
}

func stackNextSteps(plan *resolve.Plan, path string, dockerInstalled bool) []string {
	lines := []string{
		tui.Muted("Next steps:"),
		"  cd " + path,
	}

	if plan.Root != nil {
		return workspaceNextSteps(plan, lines, dockerInstalled)
	}

	if plan.Target.Stack.Kind == "mobile" {
		if plan.Target.Stack.ID == "ios/swiftui" {
			return append(lines,
				"  make project",
				"  make test",
				"  make build",
			)
		}

		return append(lines,
			"  ./gradlew test",
			"  ./gradlew lint",
			"  ./gradlew assembleDebug",
		)
	}

	if lines, ok := desktopNextSteps(plan, lines); ok {
		return lines
	}

	if plan.Target.Stack.ID != "next" {
		lines = append(lines, "  make install")
		lines = append(lines, databaseNextSteps(hasFeature(plan, "database"), "make ", dockerInstalled)...)

		lines = append(lines, "  make run            # http://localhost:"+cmp.Or(plan.Target.Variables["http_port"], "8080")+"/docs")

		return lines
	}

	packageManager := plan.Target.Variables["package_manager"]
	if packageManager == "" {
		packageManager = "pnpm"
	}

	lines = append(
		lines,
		"  make install        # or: "+packageInstallCommand(packageManager),
	)

	lines = append(lines, databaseNextSteps(hasFeature(plan, "database"), "make ", dockerInstalled)...)

	return append(lines, "  make dev")
}

// databaseNextSteps lists how to start and migrate the database with the given
// make command prefix.
func databaseNextSteps(needed bool, command string, dockerInstalled bool) []string {
	if !needed {
		return nil
	}

	if dockerInstalled {
		return []string{
			"  " + command + "db-up          # start Postgres with Docker",
			"  " + command + "db-migrate     # create the database schema",
		}
	}

	return []string{
		"  # Docker is not installed: https://docs.docker.com/get-docker/",
		"  # Install it, then run: " + command + "db-up",
		"  # Or point DATABASE_URL in .env at an existing Postgres and run:",
		"  " + command + "db-migrate",
	}
}

func workspaceNextSteps(plan *resolve.Plan, lines []string, dockerInstalled bool) []string {
	lines = append(lines, "  make install")

	if plan.API != nil {
		database := targetHasFeature(plan.API, "database")
		lines = append(lines, databaseNextSteps(database, "make -C apps/api ", dockerInstalled)...)
		lines = append(lines, "  make api-dev        # API")
	}

	if targetByPath(plan, "apps/web") != nil {
		lines = append(lines, "  make web-dev        # Next.js")
	}

	mobiles := make([]string, 0, 2)

	for _, path := range []string{"apps/android", "apps/ios"} {
		if target := targetByPath(plan, path); target != nil {
			mobiles = append(mobiles, target.Stack.Name)
		}
	}

	if len(mobiles) > 0 {
		lines = append(lines, "  make mobile-build    # "+strings.Join(mobiles, ", "))
	}

	if target := targetByPath(plan, "apps/desktop"); target != nil {
		label := "Electron"

		switch target.Stack.ID {
		case "desktop/egui":
			label = "egui"
		case "desktop/gpui":
			label = "GPUI"
		}

		lines = append(lines, "  make desktop-dev    # "+label)
	}

	return append(lines, "  make test")
}

func desktopNextSteps(plan *resolve.Plan, lines []string) ([]string, bool) {
	switch plan.Target.Stack.ID {
	case "desktop/electron":
		return append(
			lines,
			"  make install",
			"  make dev            # hot reload: renderer HMR, main/preload restart",
			"  make test",
			"  make build",
		), true
	case "desktop/egui", "desktop/gpui":
		return append(
			lines,
			"  make install",
			"  make dev-tools      # once: installs cargo-watch",
			"  make dev            # rebuild + restart on every save",
			"  make test",
			"  make build",
		), true
	default:
		return lines, false
	}
}

func isDockerInstalled() bool {
	_, err := exec.LookPath("docker")

	return err == nil
}

func packageInstallCommand(packageManager string) string {
	switch packageManager {
	case "npm":
		return "npm install"
	case "bun":
		return "bun install"
	default:
		return "pnpm install"
	}
}

func targetByPath(plan *resolve.Plan, targetPath string) *resolve.TargetPlan {
	for index := range plan.Targets {
		if plan.Targets[index].Path == targetPath {
			return &plan.Targets[index]
		}
	}

	return nil
}

func targetHasFeature(target *resolve.TargetPlan, featureID string) bool {
	return slices.ContainsFunc(target.Overlays, func(overlay resolve.OverlayPlan) bool {
		return overlay.FeatureID == featureID
	})
}

func hasFeature(plan *resolve.Plan, featureID string) bool {
	for _, target := range plan.Targets {
		for _, overlay := range target.Overlays {
			if overlay.FeatureID == featureID {
				return true
			}
		}
	}

	for _, overlay := range plan.Target.Overlays {
		if overlay.FeatureID == featureID {
			return true
		}
	}

	return false
}

func isInteractive(cmd *cobra.Command, newOpts *newOptions) bool {
	if newOpts.noInput {
		return false
	}

	reader := cmd.InOrStdin()

	file, ok := reader.(*os.File)
	if !ok {
		return false
	}

	//nolint:gosec // file descriptors fit in int on supported platforms.
	return term.IsTerminal(int(file.Fd()))
}
