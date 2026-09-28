package git

import (
	"context"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func pullCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pull",
		Short: "Pull workspace repositories",
		Long:  "Run git pull in every selected cloned repository. Requires network; conflicts or other failures fail only that repository.",
		Annotations: map[string]string{doc.DetailKey: "Run git pull in every selected cloned repository; uncloned repositories are skipped (NOT_CLONED).\n" +
			"--rebase pulls with --rebase instead of merging; when the flag is not given, the workspace property git.pull.rebase decides.\n" +
			"Pulling hits the network; conflicts or other git failures fail only that repository (exit 1 overall).\n" +
			"--json adds detail.rebase (whether rebasing was applied)."},
		Example: `  barista git pull
  barista git pull --rebase`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "pull", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				rebase, _ := cmd.Flags().GetBool("rebase")
				if !cmd.Flags().Changed("rebase") {
					if v, ok := ws.Props.Bool("git.pull.rebase"); ok {
						rebase = v
					}
				}
				return gitrun.Pull(ctx, ws, repo, rebase)
			})
			return nil
		},
	}
	cmd.Flags().Bool("rebase", false, "rebase while pulling")
	return cmd
}
