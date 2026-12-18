package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BoatengPeter/smokeforge/internal/manifest"
	"github.com/BoatengPeter/smokeforge/internal/resolve"
	"github.com/charmbracelet/huh"
)

const (
	fullstackKind = "fullstack"
	workspaceKind = "workspace"

	// visibleFeatures is how many feature rows show before the list scrolls.
	visibleFeatures = 14
)

// WizardResult holds the choices collected by the interactive wizard.
type WizardResult struct {
	Kind      string
	Stack     string
	Backend   string
	Frontend  string
	Desktop   string
	Mobiles   []string
	Name      string
	Preset    string
	Features  []string
	Variables map[string]string
}

// Wizard collects a project selection from the user.
type Wizard struct {
	Manifest    *manifest.Manifest
	RegistryDir string
	In          io.Reader
	Out         io.Writer
	Result      WizardResult
	// NameGiven skips the project name question.
	NameGiven bool
	// CheckName rejects a valid name that cannot be used, such as one whose
	// folder already exists.
	CheckName func(name string) error

	loadVariables func() (map[string][]wizardVariable, error)
	runForm       func(ctx context.Context, form *huh.Form) error
}

type wizardVariable struct {
	name         string
	prompt       string
	defaultValue string
	choices      []string
	spec         manifest.TemplateVariable
	value        *string
}

// choices holds one independent answer per question variant. Every kind has its
// own stack list, and every kind, stack, and preset has its own feature list, so
// going back and changing an earlier answer never mixes selections.
type choices struct {
	kind     string
	stacks   map[string]*string
	presets  map[string]*string
	features map[string]*[]string
}

func (c *choices) stack() string {
	if stack := c.stacks[c.kind]; stack != nil {
		return *stack
	}

	return ""
}

func (c *choices) preset() string {
	if preset := c.presets[c.kind+"|"+c.stack()]; preset != nil {
		return *preset
	}

	return ""
}

func (c *choices) selected() *[]string {
	return c.features[c.featureKey()]
}

func (c *choices) featureKey() string {
	return c.kind + "|" + c.stack() + "|" + c.preset()
}

func (c *choices) has(feature string) bool {
	features := c.selected()

	return features != nil && slices.Contains(*features, feature)
}

// Run executes the interactive wizard. It aborts cleanly when the user cancels.
func (w *Wizard) Run(ctx context.Context) error {
	kinds := availableKinds(w.Manifest)
	if len(kinds) == 0 {
		return errors.New("wizard: the registry has no selectable kinds")
	}

	answers := w.newChoices(kinds)
	targets := defaultWorkspaceTargets(w.Manifest, w.Result)
	desktopStackID := defaultWorkspaceStackID(stacksForKind(w.Manifest, "desktop"), w.Result.Desktop)
	name := w.Result.Name
	mediaProvider := currentVariant(w.Result.Features, "media-provider")
	compression := slices.Contains(w.Result.Features, "compression:gzip")

	variableValues, err := w.variables()
	if err != nil {
		return err
	}

	groups := []*huh.Group{w.kindGroup(kinds, answers)}
	groups = append(groups, w.stackGroups(kinds, answers)...)
	groups = append(groups, w.nameGroup(&name))
	groups = append(groups, w.workspaceGroups(answers, &targets, &desktopStackID, variableValues)...)
	groups = append(groups, w.presetGroups(kinds, answers)...)
	groups = append(groups, w.featureGroups(kinds, answers, &targets)...)
	groups = append(groups, w.mediaProviderGroups(answers, &mediaProvider)...)
	groups = append(groups, w.compressionGroup(answers, &compression))
	groups = append(groups, w.variableGroups(answers, selectableStacks(w.Manifest, kinds), variableValues)...)

	if err := w.run(ctx, newForm(w, groups...)); err != nil {
		return fmt.Errorf("wizard: %w", err)
	}

	features := make([]string, 0)
	if selected := answers.selected(); selected != nil {
		features = slices.Clone(*selected)
	}

	if answers.kind == workspaceKind {
		if !slices.Contains(targets, "api") {
			features = slices.Clone(w.Result.Features)
		}

		w.Result, err = w.workspaceResult(targets, answers.stack(), desktopStackID, strings.TrimSpace(name), features, variableValues)

		return err
	}

	stack, ok := findStackByID(w.Manifest, answers.stack())
	if !ok {
		return fmt.Errorf("wizard: unknown stack %q", answers.stack())
	}

	if err := validateFeatureVariants(features); err != nil {
		return err
	}

	features = syncMediaProvider(w.Manifest, stack, features, mediaProvider)
	features = syncCompression(stack, features, compression)
	w.Result = w.singleResult(answers.kind, stack.ID, strings.TrimSpace(name), features, variableValues[stack.ID])

	return nil
}

// singleResult leaves Preset empty: the ticked features are the whole choice, and
// a preset would add back what the user removed.
func (w *Wizard) singleResult(kind, stackID, name string, features []string, values []wizardVariable) WizardResult {
	variables := make(map[string]string, len(values))
	for _, variable := range values {
		variables[variable.name] = strings.TrimSpace(*variable.value)
	}

	result := WizardResult{Kind: kind, Stack: stackID, Name: name, Features: features, Variables: variables}

	if kind == fullstackKind {
		result.Backend = stackID
		result.Frontend = cmp.Or(w.Result.Frontend, "next")
		result.Desktop = w.Result.Desktop
		result.Mobiles = append([]string{}, w.Result.Mobiles...)
		result.Stack = ""
	}

	return result
}

func (w *Wizard) variables() (map[string][]wizardVariable, error) {
	if w.loadVariables != nil {
		return w.loadVariables()
	}

	return loadWizardVariables(w.RegistryDir, w.Manifest, w.Result.Variables)
}

func (w *Wizard) run(ctx context.Context, form *huh.Form) error {
	if w.runForm != nil {
		return w.runForm(ctx, form)
	}

	return form.RunWithContext(ctx)
}

func (w *Wizard) newChoices(kinds []string) *choices {
	answers := &choices{
		kind:     kinds[0],
		stacks:   make(map[string]*string),
		presets:  make(map[string]*string),
		features: make(map[string]*[]string),
	}

	if slices.Contains(kinds, w.Result.Kind) {
		answers.kind = w.Result.Kind
	}

	for _, kind := range kinds {
		stacks := wizardStacksForKind(w.Manifest, kind)

		preferred := w.Result.Stack
		if kind == fullstackKind || kind == workspaceKind {
			preferred = cmp.Or(w.Result.Backend, preferred)
		}

		selected := ""
		if len(stacks) > 0 {
			selected = stacks[0].ID
		}

		if stackIDIn(preferred, stacks) {
			selected = preferred
		}

		answers.stacks[kind] = &selected

		for _, stack := range stacks {
			w.addFeatureChoices(answers, kind, stack)
		}
	}

	return answers
}

func (w *Wizard) addFeatureChoices(answers *choices, kind string, stack manifest.Stack) {
	presets := presetsForStack(w.Manifest, kind, stack)

	preset := defaultPresetIDForStack(w.Manifest, kind, stack)
	if presetIDIn(w.Result.Preset, presets) {
		preset = w.Result.Preset
	}

	answers.presets[kind+"|"+stack.ID] = &preset
	options := wizardFeatureOptions(w.Manifest, kind, stack)

	for _, id := range append(presetIDs(presets), "") {
		values := presetFeatures(w.Manifest, id)
		if len(w.Result.Features) > 0 {
			values = normalizeFeatures(w.Manifest, w.Result.Features)
		}

		values = filterFeatureValues(values, options)
		answers.features[kind+"|"+stack.ID+"|"+id] = &values
	}
}

func presetIDs(presets []manifest.Preset) []string {
	ids := make([]string, 0, len(presets)+1)
	for _, preset := range presets {
		ids = append(ids, preset.ID)
	}

	return ids
}

// normalizeFeatures adds the default variant to features given without one, so
// they match the wizard's option values.
func normalizeFeatures(m *manifest.Manifest, values []string) []string {
	normalized := make([]string, 0, len(values))

	for _, value := range values {
		index := slices.IndexFunc(m.Features, func(feature manifest.Feature) bool { return feature.ID == value })
		if index >= 0 && len(m.Features[index].Variants) > 0 {
			variants := m.Features[index].Variants

			variant := variants[0].ID
			for _, candidate := range variants {
				if candidate.Default {
					variant = candidate.ID
				}
			}

			value += ":" + variant
		}

		normalized = append(normalized, value)
	}

	return normalized
}

func (w *Wizard) kindGroup(kinds []string, answers *choices) *huh.Group {
	given := slices.Contains(kinds, w.Result.Kind)

	return huh.NewGroup(
		huh.NewSelect[string]().
			Title("What kind of project is this?").
			Options(kindOptions(kinds)...).
			Value(&answers.kind),
	).WithHideFunc(func() bool { return given })
}

// stackGroups asks for a stack only when the kind offers a choice and no flag
// made it already.
func (w *Wizard) stackGroups(kinds []string, answers *choices) []*huh.Group {
	groups := make([]*huh.Group, 0, len(kinds))

	for _, kind := range kinds {
		stacks := wizardStacksForKind(w.Manifest, kind)
		given := stackIDIn(w.Result.Stack, stacks) || stackIDIn(w.Result.Backend, stacks)

		if kind == workspaceKind || len(stacks) < 2 || given {
			continue
		}

		title := "Which stack should it use?"
		if kind == fullstackKind {
			title = "Which API stack should it use?"
		}

		groups = append(groups, huh.NewGroup(
			huh.NewSelect[string]().
				Title(title).
				Options(stackOptions(stacks)...).
				Value(answers.stacks[kind]),
		).WithHideFunc(func() bool { return answers.kind != kind }))
	}

	return groups
}

func (w *Wizard) nameGroup(name *string) *huh.Group {
	return huh.NewGroup(
		huh.NewInput().
			Title("Project name").
			Placeholder("Acme App").
			Value(name).
			Validate(func(value string) error {
				if err := resolve.ValidateProjectName(value); err != nil {
					return err
				}

				if w.CheckName != nil {
					return w.CheckName(value)
				}

				return nil
			}).
			WithWidth(60),
	).WithHideFunc(func() bool { return w.NameGiven })
}

//nolint:gocyclo // Workspace target defaults reflect every optional client lane.
func defaultWorkspaceTargets(m *manifest.Manifest, result WizardResult) []string {
	available := workspaceTargetMap(m)
	targets := make([]string, 0, 5)

	if result.Backend != "" && available["api"] {
		targets = append(targets, "api")
	}

	if result.Frontend != "" && available["web"] {
		targets = append(targets, "web")
	}

	if result.Desktop != "" && available["desktop"] {
		targets = append(targets, "desktop")
	}

	for _, mobile := range result.Mobiles {
		switch mobile {
		case "android/compose":
			if available["android"] {
				targets = append(targets, "android")
			}
		case "ios/swiftui":
			if available["ios"] {
				targets = append(targets, "ios")
			}
		}
	}

	if len(targets) > 0 {
		return targets
	}

	for _, target := range []string{"api", "web", "desktop", "android", "ios"} {
		if available[target] {
			targets = append(targets, target)
		}
	}

	if len(targets) > 1 {
		return targets[:2]
	}

	return targets
}

func workspaceTargetMap(m *manifest.Manifest) map[string]bool {
	available := make(map[string]bool)
	available["api"] = len(stacksForKind(m, "backend")) > 0
	available["web"] = len(stacksForKind(m, "frontend")) > 0
	available["desktop"] = len(stacksForKind(m, "desktop")) > 0

	for _, stack := range stacksForKind(m, "mobile") {
		switch stack.ID {
		case "android/compose":
			available["android"] = true
		case "ios/swiftui":
			available["ios"] = true
		}
	}

	return available
}

func workspaceTargetOptions(m *manifest.Manifest) []huh.Option[string] {
	available := workspaceTargetMap(m)
	options := make([]huh.Option[string], 0, 5)

	for _, target := range []string{"api", "web", "desktop", "android", "ios"} {
		if available[target] {
			options = append(options, huh.NewOption(workspaceTargetLabel(target), target))
		}
	}

	return options
}

func workspaceTargetLabel(target string) string {
	switch target {
	case "api":
		return "API"
	case "web":
		return "Web (Next.js)"
	case "desktop":
		return "Desktop"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	default:
		return target
	}
}

func defaultWorkspaceStackID(stacks []manifest.Stack, selected string) string {
	selected = strings.TrimSpace(selected)
	if selected != "" {
		if stackIDIn(selected, stacks) {
			return selected
		}

		if !strings.Contains(selected, "/") {
			for _, stack := range stacks {
				if stack.ID == "desktop/"+selected {
					return stack.ID
				}
			}
		}
	}

	if len(stacks) == 0 {
		return ""
	}

	return stacks[0].ID
}

func (w *Wizard) workspaceGroups(
	answers *choices,
	targets *[]string,
	desktopStackID *string,
	variableValues map[string][]wizardVariable,
) []*huh.Group {
	hiddenWithout := func(target string) func() bool {
		return func() bool {
			return answers.kind != workspaceKind || !slices.Contains(*targets, target)
		}
	}
	groups := []*huh.Group{
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Which targets should the workspace include?").
				Description("Select an API and any combination of web, desktop, Android, and iOS.").
				Options(workspaceTargetOptions(w.Manifest)...).
				Validate(func(values []string) error {
					if len(values) == 0 {
						return errors.New("choose at least one target (x ticks it)")
					}

					return nil
				}).
				Value(targets),
		).WithHideFunc(func() bool { return answers.kind != workspaceKind }),
	}

	if api := answers.stacks[workspaceKind]; api != nil && w.Result.Backend == "" {
		groups = append(groups, huh.NewGroup(
			huh.NewSelect[string]().
				Title("Which API stack should it use?").
				Options(stackOptions(stacksForKind(w.Manifest, "backend"))...).
				Value(api),
		).WithHideFunc(hiddenWithout("api")))
	}

	if desktopStacks := stacksForKind(w.Manifest, "desktop"); len(desktopStacks) > 0 {
		groups = append(groups, huh.NewGroup(
			huh.NewSelect[string]().
				Title("Which desktop stack should it use?").
				Options(stackOptions(desktopStacks)...).
				Value(desktopStackID),
		).WithHideFunc(hiddenWithout("desktop")))
	}

	if root, ok := findStackByID(w.Manifest, "workspace/monorepo"); ok {
		if fields := wizardVariableFields(variableValues[root.ID]); len(fields) > 0 {
			groups = append(groups, huh.NewGroup(fields...).WithHideFunc(func() bool {
				return answers.kind != workspaceKind
			}))
		}
	}

	return groups
}

func wizardVariableFields(variables []wizardVariable) []huh.Field {
	fields := make([]huh.Field, 0, len(variables))
	for index := range variables {
		variable := &variables[index]
		if len(variable.choices) > 0 {
			fields = append(fields, huh.NewSelect[string]().
				Title(variable.prompt).
				Options(huh.NewOptions(variable.choices...)...).
				Value(variable.value))

			continue
		}

		fields = append(fields, huh.NewInput().
			Title(variable.prompt).
			Placeholder(variable.defaultValue).
			Value(variable.value).
			Validate(variableValidator(variable.spec)).
			WithWidth(60))
	}

	return fields
}

//nolint:gocyclo // Result assembly validates each optional target lane.
func (w *Wizard) workspaceResult(
	targets []string,
	apiStackID, desktopStackID, name string,
	features []string,
	variableValues map[string][]wizardVariable,
) (WizardResult, error) {
	if len(targets) == 0 {
		return WizardResult{}, errors.New("wizard: workspace requires at least one target")
	}

	root, ok := findStackByID(w.Manifest, "workspace/monorepo")
	if !ok {
		return WizardResult{}, errors.New("wizard: workspace/monorepo stack is unavailable")
	}

	result := WizardResult{
		Kind:     workspaceKind,
		Name:     name,
		Features: slices.Clone(features),
	}

	activeStacks := []manifest.Stack{root}

	if slices.Contains(targets, "api") {
		stack, found := findStackByID(w.Manifest, apiStackID)
		if !found || stack.Kind != "backend" {
			return WizardResult{}, errors.New("wizard: choose an API stack")
		}

		result.Backend = stack.ID
		activeStacks = append(activeStacks, stack)
	}

	if slices.Contains(targets, "web") {
		frontendStacks := stacksForKind(w.Manifest, "frontend")
		if len(frontendStacks) == 0 {
			return WizardResult{}, errors.New("wizard: no web stack is available")
		}

		result.Frontend = frontendStacks[0].ID
		activeStacks = append(activeStacks, frontendStacks[0])
	}

	if slices.Contains(targets, "desktop") {
		stack, found := findStackByID(w.Manifest, desktopStackID)
		if !found || stack.Kind != "desktop" {
			return WizardResult{}, errors.New("wizard: choose a desktop stack")
		}

		result.Desktop = stack.ID
		activeStacks = append(activeStacks, stack)
	}

	for _, target := range []string{"android", "ios"} {
		if !slices.Contains(targets, target) {
			continue
		}

		stackID := "android/compose"
		if target == "ios" {
			stackID = "ios/swiftui"
		}

		stack, found := findStackByID(w.Manifest, stackID)
		if !found || stack.Kind != "mobile" {
			return WizardResult{}, fmt.Errorf("wizard: %s stack is unavailable", target)
		}

		result.Mobiles = append(result.Mobiles, stack.ID)
		activeStacks = append(activeStacks, stack)
	}

	result.Variables = make(map[string]string)

	for _, stack := range activeStacks {
		for _, variable := range variableValues[stack.ID] {
			if _, exists := result.Variables[variable.name]; exists {
				continue
			}

			result.Variables[variable.name] = strings.TrimSpace(*variable.value)
		}
	}

	return result, nil
}

func (w *Wizard) presetGroups(kinds []string, answers *choices) []*huh.Group {
	groups := make([]*huh.Group, 0)

	for _, kind := range kinds {
		for _, stack := range wizardStacksForKind(w.Manifest, kind) {
			presets := presetsForStack(w.Manifest, kind, stack)
			given := len(w.Result.Features) > 0 || presetIDIn(w.Result.Preset, presets)

			if kind == workspaceKind || len(presets) < 2 || given {
				continue
			}

			groups = append(groups, huh.NewGroup(
				huh.NewSelect[string]().
					Title("Which preset should it start from?").
					Description("You can adjust individual features next. Shift+Tab goes back.").
					Options(presetOptions(presets)...).
					Value(answers.presets[kind+"|"+stack.ID]),
			).WithHideFunc(func() bool {
				return answers.kind != kind || answers.stack() != stack.ID
			}))
		}
	}

	return groups
}

func (w *Wizard) featureGroups(kinds []string, answers *choices, targets *[]string) []*huh.Group {
	groups := make([]*huh.Group, 0, len(answers.features))

	for _, kind := range kinds {
		for _, stack := range wizardStacksForKind(w.Manifest, kind) {
			options := wizardFeatureOptions(w.Manifest, kind, stack)
			if len(options) == 0 {
				continue
			}

			for _, preset := range append(presetIDs(presetsForStack(w.Manifest, kind, stack)), "") {
				key := kind + "|" + stack.ID + "|" + preset

				groups = append(groups, huh.NewGroup(
					featureSelect(options, answers.features[key]),
				).WithHideFunc(func() bool {
					withoutAPI := kind == workspaceKind && !slices.Contains(*targets, "api")

					return withoutAPI || answers.featureKey() != key
				}))
			}
		}
	}

	return groups
}

func featureSelect(options []huh.Option[string], values *[]string) *huh.MultiSelect[string] {
	description := "x ticks or unticks. Required companions are added automatically."
	if len(options) > visibleFeatures {
		description = fmt.Sprintf("%d features; scroll down for more. %s", len(options), description)
	}

	return huh.NewMultiSelect[string]().
		Title("Which features should be included?").
		Description(description).
		Options(slices.Clone(options)...).
		Height(min(len(options), visibleFeatures) + 2).
		Validate(validateFeatureVariants).
		Value(values)
}

func (w *Wizard) mediaProviderGroups(answers *choices, mediaProvider *string) []*huh.Group {
	groups := make([]*huh.Group, 0)

	for _, stack := range stacksForKind(w.Manifest, "backend") {
		options := variantOptions(w.Manifest, "media-provider", stack)
		if len(options) == 0 {
			continue
		}

		groups = append(groups, huh.NewGroup(
			huh.NewSelect[string]().
				Title("Which media provider should it use?").
				Description("Choose storage and transformation infrastructure.").
				Options(options...).
				Value(mediaProvider),
		).WithHideFunc(func() bool {
			return answers.kind == workspaceKind || answers.stack() != stack.ID || !answers.has("media")
		}))
	}

	return groups
}

func (w *Wizard) compressionGroup(answers *choices, enabled *bool) *huh.Group {
	return huh.NewGroup(
		huh.NewConfirm().
			Title("Enable gzip queue compression?").
			Description("Only available with the RabbitMQ queue.").
			Value(enabled),
	).WithHideFunc(func() bool {
		return answers.kind == workspaceKind || !answers.has("queue:rabbitmq")
	})
}

func (w *Wizard) variableGroups(
	answers *choices,
	stacks []manifest.Stack,
	variableValues map[string][]wizardVariable,
) []*huh.Group {
	groups := make([]*huh.Group, 0, len(stacks))

	for _, stack := range stacks {
		fields := wizardVariableFields(variableValues[stack.ID])
		if len(fields) == 0 {
			continue
		}

		groups = append(groups, huh.NewGroup(fields...).WithHideFunc(func() bool {
			return answers.kind == workspaceKind || answers.stack() != stack.ID
		}))
	}

	return groups
}

func availableKinds(m *manifest.Manifest) []string {
	kinds := make([]string, 0, len(m.Kinds))
	for _, name := range slices.Sorted(maps.Keys(m.Kinds)) {
		if m.Kinds[name].Max < 1 {
			continue
		}

		if len(stacksForKind(m, name)) == 0 {
			continue
		}

		kinds = append(kinds, name)
	}

	return kinds
}

func selectableStacks(m *manifest.Manifest, kinds []string) []manifest.Stack {
	stacks := make([]manifest.Stack, 0, len(m.Stacks))
	for _, stack := range m.Stacks {
		if slices.Contains(kinds, stack.Kind) || (slices.Contains(kinds, "fullstack") && (stack.Kind == "backend" || stack.Kind == "frontend")) {
			stacks = append(stacks, stack)
		}
	}

	return stacks
}

func wizardStacksForKind(m *manifest.Manifest, kind string) []manifest.Stack {
	if kind == fullstackKind || kind == workspaceKind {
		return stacksForKind(m, "backend")
	}

	return stacksForKind(m, kind)
}

func wizardFeatureOptions(m *manifest.Manifest, kind string, stack manifest.Stack) []huh.Option[string] {
	if kind != fullstackKind {
		return featureOptions(m, stack)
	}

	options := prefixFeatureOptions(featureOptions(m, stack), "[API] ")

	seen := make(map[string]bool, len(options))
	for _, option := range options {
		seen[option.Value] = true
	}

	if frontend, ok := findStackByID(m, "next"); ok {
		for _, option := range featureOptions(m, frontend) {
			if option.Value == "auth:session" || seen[option.Value] {
				continue
			}

			options = append(options, huh.NewOption("[Web] "+option.Key, option.Value))
			seen[option.Value] = true
		}
	}

	return options
}

func prefixFeatureOptions(options []huh.Option[string], prefix string) []huh.Option[string] {
	prefixed := make([]huh.Option[string], 0, len(options))
	for _, option := range options {
		prefixed = append(prefixed, huh.NewOption(prefix+option.Key, option.Value))
	}

	return prefixed
}

func stacksForKind(m *manifest.Manifest, kind string) []manifest.Stack {
	stacks := make([]manifest.Stack, 0, len(m.Stacks))
	for _, stack := range m.Stacks {
		if stack.Kind == kind {
			stacks = append(stacks, stack)
		}
	}

	return stacks
}

func stackIDIn(id string, stacks []manifest.Stack) bool {
	for _, stack := range stacks {
		if stack.ID == id {
			return true
		}
	}

	return false
}

func findStackByID(m *manifest.Manifest, id string) (manifest.Stack, bool) {
	for _, stack := range m.Stacks {
		if stack.ID == id {
			return stack, true
		}
	}

	return manifest.Stack{}, false
}

func stackOptions(stacks []manifest.Stack) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(stacks))
	for _, stack := range stacks {
		options = append(options, huh.NewOption(stack.Name+" ("+stack.ID+")", stack.ID))
	}

	return options
}

var kindDescriptions = map[string]string{
	"backend":   "an API in Go or Rust",
	"desktop":   "a desktop app",
	"frontend":  "a Next.js website or web app",
	"fullstack": "an API and a Next.js web app together",
	"mobile":    "an Android or iOS app",
	"workspace": "any mix of API, web, desktop, and mobile",
}

func kindOptions(kinds []string) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(kinds))
	for _, kind := range kinds {
		label := strings.ToUpper(kind[:1]) + kind[1:]
		if description := kindDescriptions[kind]; description != "" {
			label += " — " + description
		}

		options = append(options, huh.NewOption(label, kind))
	}

	return options
}

func presetOptions(presets []manifest.Preset) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(presets))
	for _, preset := range presets {
		label := preset.Name
		if preset.Description != "" {
			label += " — " + preset.Description
		}

		options = append(options, huh.NewOption(label, preset.ID))
	}

	return options
}

func presetFeatures(m *manifest.Manifest, presetID string) []string {
	preset := m.FindPreset(presetID)
	if preset == nil {
		return make([]string, 0)
	}

	return slices.Clone(preset.Features)
}

func presetsForStack(m *manifest.Manifest, kind string, stack manifest.Stack) []manifest.Preset {
	presets := presetsForKind(m, kind)
	if kind == fullstackKind {
		return presets
	}

	filtered := make([]manifest.Preset, 0, len(presets))
	for _, preset := range presets {
		if len(preset.Stacks) > 0 && !slices.Contains(preset.Stacks, stack.ID) {
			continue
		}

		if len(preset.Stacks) == 0 && !presetSupportsStack(m, preset, stack) {
			continue
		}

		filtered = append(filtered, preset)
	}

	return filtered
}

func presetSupportsStack(m *manifest.Manifest, preset manifest.Preset, stack manifest.Stack) bool {
	for _, raw := range preset.Features {
		featureID, variantID, _ := strings.Cut(raw, ":")

		var feature manifest.Feature

		found := false

		for _, candidate := range m.Features {
			if candidate.ID == featureID {
				feature = candidate
				found = true

				break
			}
		}

		if !found || !featureSupportsStack(feature, variantID, stack) {
			return false
		}
	}

	return true
}

func featureSupportsStack(feature manifest.Feature, variantID string, stack manifest.Stack) bool {
	if !supportsStack(feature, stack) {
		return false
	}

	if len(feature.Variants) == 0 {
		return feature.Overlays[stack.ID] != ""
	}

	for _, variant := range feature.Variants {
		if variantID != "" && variant.ID != variantID {
			continue
		}

		if variant.Overlays[stack.ID] != "" {
			return true
		}
	}

	return false
}

func defaultPresetIDForStack(m *manifest.Manifest, kind string, stack manifest.Stack) string {
	presets := presetsForStack(m, kind, stack)
	for _, preset := range presets {
		if preset.Default {
			return preset.ID
		}
	}

	if len(presets) == 0 {
		return ""
	}

	return presets[0].ID
}

func presetsForKind(m *manifest.Manifest, kind string) []manifest.Preset {
	presets := make([]manifest.Preset, 0, len(m.Presets))
	for _, preset := range m.Presets {
		if preset.AppliesToKind(kind) {
			presets = append(presets, preset)
		}
	}

	return presets
}

func presetIDIn(id string, presets []manifest.Preset) bool {
	for _, preset := range presets {
		if preset.ID == id {
			return true
		}
	}

	return false
}

func featureOptions(m *manifest.Manifest, stack manifest.Stack) []huh.Option[string] {
	options := allFeatureOptions(m, stack)
	filtered := make([]huh.Option[string], 0, len(options))

	for _, option := range options {
		featureID, _, _ := strings.Cut(option.Value, ":")
		if featureID == "media-provider" || featureID == "compression" {
			continue
		}

		filtered = append(filtered, option)
	}

	return filtered
}

func allFeatureOptions(m *manifest.Manifest, stack manifest.Stack) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(m.Features))

	for _, feature := range m.Features {
		if !supportsStack(feature, stack) {
			continue
		}

		if len(feature.Variants) == 0 {
			if feature.Overlays[stack.ID] == "" {
				continue
			}

			options = append(options, huh.NewOption(feature.Name, feature.ID))

			continue
		}

		for _, variant := range feature.Variants {
			if variant.Overlays[stack.ID] == "" {
				continue
			}

			options = append(options, huh.NewOption(
				feature.Name+" — "+variant.Name,
				feature.ID+":"+variant.ID,
			))
		}
	}

	return options
}

func validateFeatureVariants(values []string) error {
	seen := make(map[string]string, len(values))
	for _, value := range values {
		featureID, variantID, _ := strings.Cut(value, ":")
		if variantID == "" {
			continue
		}

		if previous, ok := seen[featureID]; ok && previous != variantID {
			return fmt.Errorf("feature %q was selected as both %q and %q; choose one variant", featureID, previous, variantID)
		}

		seen[featureID] = variantID
	}

	return nil
}

func filterFeatureValues(values []string, options []huh.Option[string]) []string {
	allowed := make(map[string]bool, len(options))
	for _, option := range options {
		allowed[option.Value] = true
	}

	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if allowed[value] {
			filtered = append(filtered, value)
		}
	}

	return filtered
}

func supportsStack(feature manifest.Feature, stack manifest.Stack) bool {
	if len(feature.Stacks) > 0 && !slices.Contains(feature.Stacks, stack.ID) {
		return false
	}

	return len(feature.Kinds) == 0 || slices.Contains(feature.Kinds, stack.Kind)
}

func variantOptions(
	m *manifest.Manifest,
	featureID string,
	stack manifest.Stack,
) []huh.Option[string] {
	for _, feature := range m.Features {
		if feature.ID != featureID || !supportsStack(feature, stack) {
			continue
		}

		options := make([]huh.Option[string], 0, len(feature.Variants))
		for _, variant := range feature.Variants {
			if variant.Overlays[stack.ID] == "" {
				continue
			}

			options = append(options, huh.NewOption(variant.Name, variant.ID))
		}

		return options
	}

	return nil
}

func currentVariant(features []string, featureID string) string {
	for _, value := range features {
		id, variant, ok := strings.Cut(value, ":")
		if ok && id == featureID {
			return variant
		}
	}

	return ""
}

func syncMediaProvider(
	m *manifest.Manifest,
	stack manifest.Stack,
	features []string,
	provider string,
) []string {
	filtered := make([]string, 0, len(features))
	for _, value := range features {
		if !strings.HasPrefix(value, "media-provider:") {
			filtered = append(filtered, value)
		}
	}

	if !slices.Contains(filtered, "media") {
		return filtered
	}

	options := variantOptions(m, "media-provider", stack)
	if len(options) == 0 {
		return filtered
	}

	chosen := provider
	if chosen == "" {
		chosen = options[0].Value
	}

	return append(filtered, "media-provider:"+chosen)
}

func syncCompression(stack manifest.Stack, features []string, enabled bool) []string {
	filtered := make([]string, 0, len(features))
	for _, value := range features {
		if value != "compression:gzip" {
			filtered = append(filtered, value)
		}
	}

	if enabled && slices.Contains(features, "queue:rabbitmq") && supportsStack(manifest.Feature{
		ID: "compression",
	}, stack) {
		filtered = append(filtered, "compression:gzip")
	}

	return filtered
}

func loadWizardVariables(
	registryDir string,
	m *manifest.Manifest,
	provided map[string]string,
) (map[string][]wizardVariable, error) {
	result := make(map[string][]wizardVariable, len(m.Stacks))

	for _, stack := range m.Stacks {
		path := filepath.Join(
			registryDir,
			filepath.FromSlash(stack.Template),
			"template.yaml",
		)

		tmpl, err := manifest.LoadTemplateFile(path)
		if err != nil {
			return nil, fmt.Errorf("wizard: load template variables for %q: %w", stack.ID, err)
		}

		if err := tmpl.Validate(); err != nil {
			return nil, fmt.Errorf("wizard: validate template variables for %q: %w", stack.ID, err)
		}

		variables := make([]wizardVariable, 0, len(tmpl.Variables))
		for _, variable := range tmpl.Variables {
			value := variable.Default
			if providedValue := provided[variable.Name]; providedValue != "" {
				if variable.CheckValue(providedValue) == nil {
					value = providedValue
				}
			}

			valuePointer := new(string)
			*valuePointer = value

			variables = append(variables, wizardVariable{
				name:         variable.Name,
				prompt:       variable.Prompt,
				defaultValue: variable.Default,
				choices:      variable.Choices,
				spec:         variable,
				value:        valuePointer,
			})
		}

		result[stack.ID] = variables
	}

	return result, nil
}

func newForm(w *Wizard, groups ...*huh.Group) *huh.Form {
	return huh.NewForm(groups...).
		WithTheme(huh.ThemeCharm()).
		WithInput(w.In).
		WithOutput(w.Out)
}

func variableValidator(spec manifest.TemplateVariable) func(string) error {
	required := nonEmpty(spec.Name)

	return func(value string) error {
		if err := required(value); err != nil {
			return err
		}

		return spec.CheckValue(value)
	}
}

func nonEmpty(label string) func(string) error {
	return func(value string) error {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s must not be empty", label)
		}

		return nil
	}
}
