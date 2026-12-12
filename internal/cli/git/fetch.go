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
			"--prune removes remote-tracking refs that no longer exist on the remote; when the flag is not given, the workspace property git.fetch.prune decides. Explicit false disables the option even if enabled by git config. If both are unset, git config applies (detail.inheritGitConfig=true; the boolean records the barista option).\n" +
			"Fetching hits the network but never changes local branches or the worktree.\n" +
			"Failures git does not clearly identify as permanent (auth, repository not found, local ref locks) are retried up to --retries times with exponential backoff (1s, 2s, 4s, ...); --retries 0 disables, and the workspace property git.fetch.retries applies when the flag is not given. Transient transport failures often surface only as a generic 'Could not read from remote repository' message and are retried too.\n" +
			"--json adds detail.prune, detail.updated, detail.updates[] (ref/kind/old/new/commits per changed remote ref), and detail.attempts."},
		Example: `  barista git fetch
  barista git fetch --prune
  barista git fetch --retries 0`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "fetch", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				var prune *bool
				if cmd.Flags().Changed("prune") {
					v, _ := cmd.Flags().GetBool("prune")
					prune = &v
				} else if v, ok := ws.Props.Bool("git.fetch.prune"); ok {
					prune = &v
				}
				retries, _ := cmd.Flags().GetInt("retries")
				if !cmd.Flags().Changed("retries") {
					if v, ok := ws.Props.Int("git.fetch.retries"); ok {
						retries = v
					}
				}
				return gitrun.Fetch(ctx, ws, repo, prune, retries)
			})
			return nil
		},
	}
	cmd.Flags().Bool("prune", false, "prune remote-tracking refs while fetching")
	cmd.Flags().Int("retries", 10, "retry network failures up to N times with exponential backoff (0 disables)")
	return cmd
}
