package gitrun

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"barista/internal/retry"
)

var permanentGitErrorPatterns = []string{
	"authentication failed",
	"could not read username",
	"terminal prompts disabled",
	"permission denied",
	"publickey",
	"access denied",
	"host key verification failed",
	"repository not found",
	"could not be found",
	"does not appear to be a git repository",
	"the requested url returned error: 401",
	"the requested url returned error: 403",
	"the requested url returned error: 404",
	"unstaged changes",
	"index contains uncommitted changes",
	"please commit or stash",
	"cannot rebase:",
	"rebase-merge directory",
	"rebase-apply directory",
	"need to specify how to reconcile divergent branches",
	"not currently on a branch",
	"no such ref was fetched",
	"merge conflict",
	"conflict (",
	"fix conflicts",
	"unmerged",
	"would be overwritten",
	"not possible to fast-forward",
	"refusing to merge unrelated",
	"you have not concluded",
	"no tracking information",
	"couldn't find remote ref",
	"could not find remote ref",
	"cannot lock ref",
	"another git process seems to be running",
	"unable to update local ref",
	"unknown option",
	"usage:",
}

// isPermanentGitError recognizes failures retrying cannot fix: auth/permission,
// missing repository, and local-state errors (conflicts, dirty worktree, no
// upstream). Everything else — including git's generic "Could not read from
// remote repository" wrapper — is treated as potentially transient.
func isPermanentGitError(msg string) bool {
	lower := strings.ToLower(msg)
	for _, p := range permanentGitErrorPatterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// runWithRetry retries the git command on any failure retrying might fix:
// everything not matched by the permanent blacklist. Transient transport
// failures often surface only as git's generic wrapper message, and probing
// remote reachability cannot distinguish them (a throttling sshd still
// answers ls-remote), so classification is message-based by design.
func runWithRetry(ctx context.Context, dir string, retries int, args ...string) (string, int, error) {
	var out string
	attempts, err := retry.Do(ctx, retries, time.Second, func(err error) bool {
		if isPermanentGitError(err.Error()) {
			return false
		}
		return args[0] != "pull" || !pullInProgress(ctx, dir)
	}, func() error {
		var runErr error
		out, runErr = run(ctx, dir, args...)
		if runErr != nil && strings.TrimSpace(out) != "" && isPermanentGitError(out) {
			runErr = fmt.Errorf("%s: %w", strings.TrimSpace(out), runErr)
		}
		return runErr
	})
	return out, attempts, err
}

func pullInProgress(ctx context.Context, dir string) bool {
	paths, err := run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "MERGE_HEAD", "--git-path", "rebase-merge", "--git-path", "rebase-apply")
	if err != nil {
		return false
	}
	for path := range strings.SplitSeq(strings.TrimSpace(paths), "\n") {
		if filepath.IsAbs(path) {
			if _, err := os.Stat(path); err == nil {
				return true
			}
		}
	}
	return false
}
