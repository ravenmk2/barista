package gitrun

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"barista/internal/output"
	"barista/internal/retry"
	"barista/internal/workspace"
)

type RepoStatus struct {
	Branch      string
	Ahead       int
	Behind      int
	Staged      int
	Modified    int
	Untracked   int
	HasUpstream bool
	AheadKnown  bool
}

func parseStatus(ctx context.Context, dir string) (RepoStatus, error) {
	out, err := run(ctx, dir, "status", "--porcelain=v2", "--branch", "--ahead-behind")
	if err != nil {
		return RepoStatus{}, err
	}
	return parsePorcelain(out), nil
}

func parsePorcelain(out string) RepoStatus {
	var s RepoStatus
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			s.Branch = strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
		case strings.HasPrefix(line, "# branch.upstream "):
			s.HasUpstream = true
		case strings.HasPrefix(line, "# branch.ab "):
			n, err := fmt.Sscanf(strings.TrimPrefix(line, "# branch.ab "), "+%d -%d", &s.Ahead, &s.Behind)
			s.AheadKnown = err == nil && n == 2
		case strings.HasPrefix(line, "? "):
			s.Untracked++
		case len(line) >= 4 && (line[0] == '1' || line[0] == '2' || line[0] == 'u') && line[1] == ' ':
			xy := line[2:4]
			if xy[0] != '.' && xy[0] != ' ' {
				s.Staged++
			}
			if xy[1] != '.' && xy[1] != ' ' {
				s.Modified++
			}
		}
	}
	return s
}

func newResult(repo workspace.Repo, action string) output.Result {
	return output.Result{
		Name:   repo.Name,
		Path:   repo.Path,
		Action: action,
	}
}

func finish(res *output.Result, start time.Time) {
	res.DurationMs = time.Since(start).Milliseconds()
}

func fail(res *output.Result, code string, err error) output.Result {
	res.Status = output.StatusFailed
	res.Error = &output.ErrInfo{Code: code, Message: err.Error()}
	return *res
}

func skip(res *output.Result, code, message string) output.Result {
	res.Status = output.StatusSkipped
	res.Error = &output.ErrInfo{Code: code, Message: message}
	return *res
}

func Clone(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) (res output.Result) {
	start := time.Now()
	res = newResult(repo, "clone")
	defer finish(&res, start)
	dir := ws.AbsPath(repo)
	if isGitRepo(ctx, dir) {
		res.Branch = currentBranch(ctx, dir)
		return skip(&res, output.CodeRepoExists, "repository already exists")
	}
	if _, err := run(ctx, ws.Root, "clone", repo.ResolvedURL, repo.Path); err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	res.Status = output.StatusOK
	res.Branch = currentBranch(ctx, dir)
	res.Detail = map[string]any{"url": repo.ResolvedURL, "branch": res.Branch}
	return res
}

func Status(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) (res output.Result) {
	start := time.Now()
	res = newResult(repo, "status")
	defer finish(&res, start)
	dir := ws.AbsPath(repo)
	if !isGitRepo(ctx, dir) {
		return skip(&res, output.CodeNotCloned, "repository not cloned")
	}
	st, err := parseStatus(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	res.Status = output.StatusOK
	res.Branch = st.Branch
	res.Detail = map[string]any{
		"ahead":      st.Ahead,
		"behind":     st.Behind,
		"staged":     st.Staged,
		"modified":   st.Modified,
		"untracked":  st.Untracked,
		"changed":    st.Staged+st.Modified+st.Untracked > 0,
		"tracked":    st.HasUpstream,
		"aheadKnown": st.AheadKnown,
	}
	return res
}

func Checkout(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo, branch string) (res output.Result) {
	start := time.Now()
	res = newResult(repo, "checkout")
	defer finish(&res, start)
	dir := ws.AbsPath(repo)
	if !isGitRepo(ctx, dir) {
		return skip(&res, output.CodeNotCloned, "repository not cloned")
	}
	st, err := parseStatus(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	res.Branch = st.Branch
	if st.Staged+st.Modified > 0 {
		res.Detail = map[string]any{"staged": st.Staged, "modified": st.Modified}
		return skip(&res, output.CodeDirtyWorktree, "uncommitted changes in worktree")
	}
	var action string
	switch {
	case refExists(ctx, dir, "refs/heads/"+branch):
		if _, err := run(ctx, dir, "checkout", branch); err != nil {
			return fail(&res, output.CodeGitError, err)
		}
		action = "switched"
	case refExists(ctx, dir, "refs/remotes/origin/"+branch):
		if _, err := run(ctx, dir, "checkout", "--track", "origin/"+branch); err != nil {
			return fail(&res, output.CodeGitError, err)
		}
		action = "created-tracking"
	default:
		_, src, base, err := ResolveDefaultBranch(ctx, dir, repo, ws.Repos.DefaultBranch)
		if err != nil {
			var dbe *DefaultBranchError
			if errors.As(err, &dbe) {
				res.Status = output.StatusFailed
				res.Error = &output.ErrInfo{
					Code:    output.CodeDefaultBranchUnresolved,
					Message: err.Error(),
					Hint:    "set defaultBranch explicitly in .barista/repos.json",
				}
				return res
			}
			return fail(&res, output.CodeGitError, err)
		}
		if _, err := run(ctx, dir, "checkout", "--no-track", "-b", branch, base); err != nil {
			return fail(&res, output.CodeGitError, err)
		}
		action = "created"
		res.Detail = map[string]any{"baseBranch": base, "defaultBranchSource": src}
	}
	res.Status = output.StatusOK
	res.Branch = branch
	if res.Detail == nil {
		res.Detail = map[string]any{}
	}
	res.Detail["action"] = action
	return res
}

func Fetch(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo, prune *bool, retries int) (res output.Result) {
	start := time.Now()
	res = newResult(repo, "fetch")
	defer finish(&res, start)
	dir := ws.AbsPath(repo)
	if !isGitRepo(ctx, dir) {
		return skip(&res, output.CodeNotCloned, "repository not cloned")
	}
	before, err := remoteRefs(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	args := gitBoolArgs("fetch", "prune", prune)
	_, attempts, err := runWithRetry(ctx, dir, retries, args...)
	res.Detail = map[string]any{"prune": prune != nil && *prune, "attempts": attempts}
	if prune == nil {
		res.Detail["inheritGitConfig"] = true
	}
	if err != nil {
		return fail(&res, output.CodeGitError, errors.New(err.Error()+retry.AttemptsNote(attempts)))
	}
	after, err := remoteRefs(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	updates := diffRemoteRefs(before, after)
	for i := range updates {
		if updates[i].Kind != output.RefUpdated {
			continue
		}
		if n, err := countCommits(ctx, dir, updates[i].Old, updates[i].New); err == nil {
			updates[i].Commits = &n
		}
	}
	res.Status = output.StatusOK
	res.Branch = currentBranch(ctx, dir)
	res.Detail["updated"] = len(updates) > 0
	res.Detail["updates"] = updates
	return res
}

func Pull(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo, rebase *bool, retries int) (res output.Result) {
	start := time.Now()
	res = newResult(repo, "pull")
	defer finish(&res, start)
	dir := ws.AbsPath(repo)
	if !isGitRepo(ctx, dir) {
		return skip(&res, output.CodeNotCloned, "repository not cloned")
	}
	oldHEAD, err := headOID(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	args := gitBoolArgs("pull", "rebase", rebase)
	_, attempts, err := runWithRetry(ctx, dir, retries, args...)
	res.Detail = map[string]any{"rebase": rebase != nil && *rebase, "attempts": attempts}
	if rebase == nil {
		res.Detail["inheritGitConfig"] = true
	}
	if err != nil {
		return fail(&res, output.CodeGitError, errors.New(err.Error()+retry.AttemptsNote(attempts)))
	}
	newHEAD, err := headOID(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	commits := 0
	commitList := []string{}
	if newHEAD != oldHEAD {
		if n, err := countCommits(ctx, dir, oldHEAD, newHEAD); err == nil {
			commits = n
		}
		if list, err := commitSubjects(ctx, dir, oldHEAD, newHEAD); err == nil {
			commitList = list
		}
	}
	res.Status = output.StatusOK
	res.Branch = currentBranch(ctx, dir)
	res.Detail["updated"] = newHEAD != oldHEAD
	res.Detail["commits"] = commits
	res.Detail["commitList"] = commitList
	return res
}

func Push(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo, tags, allowMissing bool) (res output.Result) {
	start := time.Now()
	res = newResult(repo, "push")
	defer finish(&res, start)
	dir := ws.AbsPath(repo)
	if !isGitRepo(ctx, dir) {
		return skip(&res, output.CodeNotCloned, "repository not cloned")
	}
	if tags {
		if _, err := run(ctx, dir, "push", "--tags"); err != nil {
			return fail(&res, output.CodeGitError, err)
		}
		res.Status = output.StatusOK
		res.Branch = currentBranch(ctx, dir)
		res.Detail = map[string]any{"tags": true}
		return res
	}
	st, err := parseStatus(ctx, dir)
	if err != nil {
		return fail(&res, output.CodeGitError, err)
	}
	res.Branch = st.Branch
	if st.HasUpstream && !st.AheadKnown && !allowMissing {
		res.Status = output.StatusFailed
		res.Error = &output.ErrInfo{Code: output.CodeUpstreamMissing, Message: "configured upstream is missing locally", Hint: "fetch to refresh tracking refs, or pass --allow-missing-upstream to run git push"}
		return res
	}
	if st.HasUpstream && st.AheadKnown && st.Ahead == 0 {
		return skip(&res, output.CodeNothingToPush, "no commits ahead of upstream")
	}
	if st.HasUpstream {
		if _, err := run(ctx, dir, "push"); err != nil {
			return fail(&res, output.CodeGitError, err)
		}
		if st.AheadKnown {
			res.Detail = map[string]any{"ahead": st.Ahead}
		} else {
			res.Detail = map[string]any{"missingUpstream": true}
		}
	} else {
		if _, err := run(ctx, dir, "push", "-u", "origin", st.Branch); err != nil {
			return fail(&res, output.CodeGitError, err)
		}
		res.Detail = map[string]any{"setUpstream": true}
	}
	res.Status = output.StatusOK
	return res
}

func gitBoolArgs(action, name string, value *bool) []string {
	args := []string{action}
	if value == nil {
		return args
	}
	if !*value {
		name = "no-" + name
	}
	return append(args, "--"+name)
}
