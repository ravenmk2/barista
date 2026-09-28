package git

import (
	"context"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func fetchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fetch",
		Short: "Fetch workspace repositories",
		Long:  "Run git fetch in every selected cloned repository. Requires network; never changes local branches or the worktree.",
		Annotations: map[string]string{doc.DetailKey: "Run git fetch in every selected cloned repository; uncloned repositories are skipped (NOT_CLONED).\n" +
			"--prune removes remote-tracking refs that no longer exist on the remote; when the flag is not given, the workspace property git.fetch.prune decides.\n" +
			"Fetching hits the network but never changes local branches or the worktree.\n" +
			"--json adds detail.prune (whether pruning was applied)."},
		Example: `  barista git fetch
  barista git fetch --prune`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "fetch", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				prune, _ := cmd.Flags().GetBool("prune")
				if !cmd.Flags().Changed("prune") {
					if v, ok := ws.Props.Bool("git.fetch.prune"); ok {
						prune = v
					}
				}
				return gitrun.Fetch(ctx, ws, repo, prune)
			})
			return nil
		},
	}
	cmd.Flags().Bool("prune", false, "prune remote-tracking refs while fetching")
	return cmd
}
