package git

import (
	"context"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func pushCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Push workspace repositories",
		Long:  "Push every selected cloned repository to its upstream. Requires network; use --tags to push tags only.",
		Annotations: map[string]string{doc.DetailKey: "Push every selected cloned repository; uncloned repositories are skipped (NOT_CLONED).\n" +
			"Repositories that are not ahead of their upstream are skipped (NOTHING_TO_PUSH); a repository without an upstream is pushed with -u origin <branch>, setting the upstream automatically.\n" +
			"A configured upstream missing locally fails with UPSTREAM_MISSING. --allow-missing-upstream permits a normal git push, which may recreate the branch (detail.missingUpstream).\n" +
			"--tags pushes tags only (git push --tags), leaving branches untouched.\n" +
			"Pushing hits the network; --json adds detail.ahead, detail.setUpstream, or detail.tags."},
		Example: `  barista git push
  barista git push --tags`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "push", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				tags, _ := cmd.Flags().GetBool("tags")
				allowMissing, _ := cmd.Flags().GetBool("allow-missing-upstream")
				return gitrun.Push(ctx, ws, repo, tags, allowMissing)
			})
			return nil
		},
	}
	cmd.Flags().Bool("tags", false, "push tags")
	cmd.Flags().Bool("allow-missing-upstream", false, "allow a normal push when the configured upstream is missing locally")
	return cmd
}
