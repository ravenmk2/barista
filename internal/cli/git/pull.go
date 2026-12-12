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
			"--rebase pulls with --rebase instead of merging; when the flag is not given, the workspace property git.pull.rebase decides. Explicit false disables the option even if enabled by git config. If both are unset, git config applies (detail.inheritGitConfig=true; the boolean records the barista option).\n" +
			"Pulling hits the network; conflicts or other git failures fail only that repository (exit 1 overall).\n" +
			"Failures git does not clearly identify as permanent (auth, conflicts, dirty worktree, local ref locks) are retried up to --retries times with exponential backoff (1s, 2s, 4s, ...); --retries 0 disables, and the workspace property git.pull.retries applies when the flag is not given. Transient transport failures often surface only as a generic 'Could not read from remote repository' message and are retried too.\n" +
			"--json adds detail.rebase, detail.updated, detail.commits, detail.commitList, and detail.attempts."},
		Example: `  barista git pull
  barista git pull --rebase
  barista git pull --retries 0`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			execute(cmd, "pull", func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result {
				var rebase *bool
				if cmd.Flags().Changed("rebase") {
					v, _ := cmd.Flags().GetBool("rebase")
					rebase = &v
				} else if v, ok := ws.Props.Bool("git.pull.rebase"); ok {
					rebase = &v
				}
				retries, _ := cmd.Flags().GetInt("retries")
				if !cmd.Flags().Changed("retries") {
					if v, ok := ws.Props.Int("git.pull.retries"); ok {
						retries = v
					}
				}
				return gitrun.Pull(ctx, ws, repo, rebase, retries)
			})
			return nil
		},
	}
	cmd.Flags().Bool("rebase", false, "rebase while pulling")
	cmd.Flags().Int("retries", 10, "retry network failures up to N times with exponential backoff (0 disables)")
	return cmd
}
