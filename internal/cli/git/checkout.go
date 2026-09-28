package git

import (
	"context"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func checkoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "checkout <branch>",
		Short: "Checkout or create a branch in workspace repositories",
		Long:  "Switch every selected repository to <branch>, creating the branch when it does not exist yet. Requires a workspace; repositories with uncommitted changes are skipped.",
		Annotations: map[string]string{doc.DetailKey: "Switch every selected repository to <branch>, creating the branch when it does not exist yet.\n" +
			"Per repo, the branch resolves as: an existing local branch is checked out; otherwise a matching origin/<branch> is checked out as a new tracking branch; otherwise a new branch is created without upstream from the resolved default branch.\n" +
			"The default branch resolves from: the repo's defaultBranch in .barista/repos.json, then the workspace-level default, then origin/HEAD, then a probe of main/master/trunk.\n" +
			"Repositories with staged or modified files are skipped (DIRTY_WORKTREE); uncloned repositories are skipped (NOT_CLONED).\n" +
			"The text summary lists dirty worktrees that were skipped; --json adds detail.action (switched|created-tracking|created), detail.baseBranch, and detail.defaultBranchSource."},
		Example: `  barista git checkout main
  barista git checkout feature/auth --repo api --repo web`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			branch := args[0]
			execute(cmd, "checkout", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				return gitrun.Checkout(ctx, ws, repo, branch)
			})
			return nil
		},
	}
}
