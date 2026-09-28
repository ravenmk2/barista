package git

import (
	"context"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func cloneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "clone",
		Short: "Clone workspace repositories",
		Long:  "Clone missing workspace repositories into their configured paths. Requires network; this is the typical first step on a fresh machine.",
		Annotations: map[string]string{doc.DetailKey: "Clone missing workspace repositories into their configured paths; repositories that are already cloned are skipped (REPO_EXISTS).\n" +
			"This is the typical first step on a fresh machine: run \"barista git clone\", then \"barista git status\".\n" +
			"Cloning hits the network; authentication is handled by git itself (SSH agent or credential helpers).\n" +
			"--json adds detail.url and detail.branch."},
		Example: `  barista git clone
  barista git clone --label backend`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "clone", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				return gitrun.Clone(ctx, ws, repo)
			})
			return nil
		},
	}
}
