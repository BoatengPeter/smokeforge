package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/BoatengPeter/smokeforge/internal/engine"
	"github.com/BoatengPeter/smokeforge/internal/tui"
	"github.com/spf13/cobra"
)

//nolint:dupl // add and remove intentionally share the mutation command shape.
func newAddCmd(opts *options) *cobra.Command {
	projectDir := "."
	force := false

	cmd := &cobra.Command{
		Use:   "add <feature[:variant]>...",
		Short: "Add features to an existing project",
		Long: `Apply feature overlays to a generated project.

Required companions are added automatically. For example, adding auth also
adds its Postgres database overlay. Existing files and secrets are preserved.`,
		Example: `  smokeforge add auth --project-dir my-app
  smokeforge add analytics:posthog --project-dir my-app`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			projectContext, reg, err := loadMutationTargets(cmd, opts, projectDir)
			if err != nil {
				return err
			}

			result, err := engine.Add(cmd.Context(), engine.AddRequest{
				ProjectDir: projectContext.root,
				Registry:   reg,
				Features:   args,
				Force:      force,
			})
			if err != nil {
				return err
			}

			return printMutation(opts.out, "Features added", result, result.Added)
		},
	}

	cmd.Flags().StringVar(&projectDir, "project-dir", ".", "project directory")
	cmd.Flags().BoolVar(&force, "force", false, "apply despite local file drift")

	return cmd
}

func printMutation(
	out io.Writer,
	title string,
	result *engine.MutationResult,
	changed []string,
) error {
	features := "none"
	if len(result.State.Targets[0].Features) > 0 {
		features = strings.Join(result.State.Targets[0].Features, ", ")
	}

	lines := []string{
		tui.Field("Project", result.ProjectDir),
		tui.Field("Changed", strings.Join(changed, ", ")),
		tui.Field("Features", features),
	}
	if len(result.Refresh) > 0 {
		lines = append(lines, tui.Field("Run next", strings.Join(result.Refresh, ", ")))
	}

	_, err := fmt.Fprintln(out, tui.Box(title, lines))

	return err
}
