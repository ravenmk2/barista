package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/output"
	"barista/internal/runner"
	"barista/internal/workspace"
)

var exitCode *int

func NewCmd(exit *int) *cobra.Command {
	exitCode = exit
	cmd := &cobra.Command{
		Use:   "git",
		Short: "Run git operations across workspace repositories",
		Long:  "Run a git operation across the repositories registered in .barista/repos.json of the current barista workspace. Requires a workspace; subcommands share the same repo selection flags.",
		Annotations: map[string]string{doc.DetailKey: "Run a git operation across the repositories registered in .barista/repos.json of the current barista workspace.\n" +
			"The workspace is located by walking up from the working directory to the nearest .barista directory; outside a workspace the command exits 2.\n" +
			"Every subcommand applies the same per-repo loop: select repos, run the operation concurrently, and report one result (ok, skipped, or failed) per repo.\n" +
			"Repo selection: all repos by default; narrow with --repo <name> or --label <label> (both repeatable, union).\n" +
			"Concurrency: --parallel caps concurrent repo operations (default 10, overridable via the workspace/user parallel setting).\n" +
			"Output: a terminal shows a live progress panel followed by per-repo lines and a summary (q or Ctrl+C cancels the batch and exits 1); piped output is plain text; --json writes a {\"schemaVersion\":1,...} envelope to stdout.\n" +
			"Exit codes: 0 when no repo fails, 1 when at least one repo operation fails, 2 for usage or workspace/config errors.\n" +
			"Skipped repos (e.g. not cloned yet) never fail the run: run \"barista git clone\" to materialize missing checkouts, then \"barista git status\" for an offline overview."},
		Example: `  barista git status
  barista git pull --repo api --label backend`,
	}
	cmd.PersistentFlags().StringSlice("label", nil, "select repos by label (repeatable, union)")
	cmd.PersistentFlags().StringSlice("repo", nil, "select repos by name (repeatable, union)")
	_ = cmd.RegisterFlagCompletionFunc("label", comp.Fn(comp.Labels))
	_ = cmd.RegisterFlagCompletionFunc("repo", comp.Fn(comp.RepoNames))
	cmd.AddCommand(
		cloneCmd(),
		statusCmd(),
		checkoutCmd(),
		fetchCmd(),
		pullCmd(),
		pushCmd(),
	)
	return cmd
}

type repoOp func(ctx context.Context, ws *workspace.Workspace, repo workspace.Repo) output.Result

func execute(cmd *cobra.Command, action string, op repoOp) {
	*exitCode = 0
	jsonOut, _ := cmd.Flags().GetBool("json")
	command := strings.TrimPrefix(cmd.CommandPath(), "barista ")
	fail := func(e *output.ErrInfo) {
		fmt.Fprintf(os.Stderr, "barista: %s: %s\n", e.Code, e.Message)
		if e.Hint != "" {
			fmt.Fprintf(os.Stderr, "hint: %s\n", e.Hint)
		}
		if jsonOut {
			_ = output.WriteJSON(os.Stdout, output.ErrorEnvelope(command, e))
		}
		*exitCode = 2
	}

	cwd, err := os.Getwd()
	if err != nil {
		fail(&output.ErrInfo{Code: output.CodeWorkspaceNotFound, Message: err.Error()})
		return
	}
	ws, err := workspace.Load(cwd)
	if err != nil {
		var le *workspace.LoadError
		if errors.As(err, &le) {
			fail(&output.ErrInfo{Code: le.Code, Message: le.Message, Hint: le.Hint})
		} else {
			fail(&output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
		}
		return
	}
	repos, selErr := selectRepos(cmd, ws)
	if selErr != nil {
		fail(selErr)
		return
	}
	userCfg, err := workspace.LoadUserConfig()
	if err != nil {
		fail(&output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
		return
	}
	cfg := workspace.MergeConfig(userCfg, ws.Cfg)

	parallel := 10
	if cmd.Flags().Changed("parallel") {
		parallel, _ = cmd.Flags().GetInt("parallel")
	} else if cfg.Parallel > 0 {
		parallel = cfg.Parallel
	}
	if parallel < 1 {
		parallel = 1
	}

	tasks := make([]runner.Task[output.Result], len(repos))
	names := make([]string, len(repos))
	for i, repo := range repos {
		names[i] = repo.Name
		tasks[i] = runner.Task[output.Result]{
			Name: repo.Name,
			Run: func(ctx context.Context) output.Result {
				res := op(ctx, ws, repo)
				if ctx.Err() != nil && res.Status != output.StatusOK {
					res.Status = output.StatusFailed
					res.Error = &output.ErrInfo{Code: output.CodeInterrupted, Message: ctx.Err().Error()}
				}
				return res
			},
		}
	}
	ctx := cmd.Context()

	if jsonOut {
		results := runner.Run(ctx, tasks, parallel, nil)
		envelope := output.NewEnvelope(command, filepath.ToSlash(ws.Root), results)
		*exitCode = output.ExitCode(results)
		if ctx.Err() != nil {
			envelope.Success = false
			envelope.Error = &output.ErrInfo{Code: output.CodeInterrupted, Message: ctx.Err().Error()}
			*exitCode = 1
		}
		_ = output.WriteJSON(os.Stdout, envelope)
		return
	}
	color := output.ColorEnabled(cfg.Color)
	palette := output.NewPalette(color, cfg.ColorProfile)
	if output.StdoutIsTerminal() {
		panel := output.NewPanel(ctx, command, names, palette)
		for i := range tasks {
			name, run := tasks[i].Name, tasks[i].Run
			tasks[i].Run = func(ctx context.Context) output.Result {
				panel.Start(name)
				return run(ctx)
			}
		}
		final, err := runPanel(ctx, panel, tasks, parallel)
		output.NewTextRenderer(os.Stdout, command, palette, output.NameWidth(names)).Finish(final)
		*exitCode = output.ExitCode(final)
		if err != nil {
			fmt.Fprintf(os.Stderr, "barista: %s: %v\n", output.CodeInterrupted, err)
			*exitCode = 1
		}
		return
	}
	tr := output.NewTextRenderer(os.Stdout, command, palette, output.NameWidth(names))
	var noteMu sync.Mutex
	for i := range tasks {
		name, run := tasks[i].Name, tasks[i].Run
		tasks[i].Run = func(ctx context.Context) output.Result {
			ctx = runner.WithProgress(ctx, func(note string) {
				noteMu.Lock()
				defer noteMu.Unlock()
				fmt.Fprintf(os.Stderr, "barista: %s: %s\n", name, palette.Dim(note))
			})
			return run(ctx)
		}
	}
	results := runner.Run(ctx, tasks, parallel, tr.OnResult)
	tr.Finish(results)
	*exitCode = output.ExitCode(results)
	if ctx.Err() != nil {
		fmt.Fprintf(os.Stderr, "barista: %s: %v\n", output.CodeInterrupted, ctx.Err())
		*exitCode = 1
	}
}

func selectRepos(cmd *cobra.Command, ws *workspace.Workspace) ([]workspace.Repo, *output.ErrInfo) {
	labels, _ := cmd.Flags().GetStringSlice("label")
	names, _ := cmd.Flags().GetStringSlice("repo")
	if len(labels) == 0 && len(names) == 0 {
		if len(ws.Repos.Repos) == 0 {
			return nil, &output.ErrInfo{Code: output.CodeConfigError, Message: "no repositories configured in .barista/repos.json"}
		}
		return ws.Repos.Repos, nil
	}
	labelSet := map[string]bool{}
	for _, l := range labels {
		labelSet[l] = true
	}
	nameSet := map[string]bool{}
	for _, n := range names {
		nameSet[n] = true
	}
	var matched []workspace.Repo
	for _, r := range ws.Repos.Repos {
		if nameSet[r.Name] {
			matched = append(matched, r)
			continue
		}
		for _, l := range r.Labels {
			if labelSet[l] {
				matched = append(matched, r)
				break
			}
		}
	}
	if len(matched) == 0 {
		return nil, &output.ErrInfo{
			Code:    output.CodeNoMatchingRepos,
			Message: "no repositories match the given --label/--repo filters",
			Hint:    "check for typos in the filter values",
		}
	}
	return matched, nil
}

type progressPanel interface {
	Started() <-chan struct{}
	OnResult(int, output.Result)
	Finish()
	Wait() error
}

func runPanel(parent context.Context, panel progressPanel, tasks []runner.Task[output.Result], parallel int) ([]output.Result, error) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan []output.Result, 1)
	go func() {
		select {
		case <-ctx.Done():
			done <- nil
		case <-panel.Started():
			results := runner.Run(ctx, tasks, parallel, panel.OnResult)
			panel.Finish()
			done <- results
		}
	}()
	err := panel.Wait()
	cancel()
	return <-done, err
}
