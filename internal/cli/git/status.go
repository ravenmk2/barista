package git

import (
	"context"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show status of workspace repositories (offline)",
		Long:  "Show the status of every selected cloned repository without touching the network. Requires a workspace; ahead/behind counts come from locally cached refs.",
		Annotations: map[string]string{doc.DetailKey: "Show the status of every selected cloned repository without touching the network; ahead/behind counts come from locally cached remote-tracking refs.\n" +
			"Reports per repo: current branch, ahead/behind vs the upstream, and staged/modified/untracked counts; uncloned repositories are skipped (NOT_CLONED).\n" +
			"Text output highlights repositories with changes and ends with a \"Repositories with changes:\" trailer.\n" +
			"--json adds detail.aheadKnown (whether counts are available), detail.ahead, detail.behind, detail.staged, detail.modified, detail.untracked, detail.changed, and detail.tracked (has upstream)."},
		Example: `  barista git status
  barista git status --label backend --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "status", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				return gitrun.Status(ctx, ws, repo)
			})
			return nil
		},
	}
}
