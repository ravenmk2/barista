package repocli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/gitrun"
	"barista/internal/output"
	"barista/internal/workspace"
)

func removeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "remove <name>",
		ValidArgsFunction: comp.Fn(comp.RepoNames),
		Short:             "Unregister a repository (keeps the checkout on disk)",
		Long:              "Unregister a repository from .barista/repos.json, keeping the checkout on disk unless --delete is given.",
		Annotations: map[string]string{doc.DetailKey: "Unregister a repository from .barista/repos.json. The checkout stays on disk\n" +
			"unless --delete is given, which removes it after confirmation (requires the path\n" +
			"to be a checkout root with a matching origin, strictly inside the workspace, without other registered repositories inside it)."},
		Example: `  barista repo remove order-service
  barista repo remove order-service --delete --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*exitCode = 0
			ws, ok := loadWorkspace(cmd)
			if !ok {
				return nil
			}
			name := args[0]
			res := output.Result{Name: name, Action: "remove"}
			failRes := func(e *output.ErrInfo) {
				res.Status = output.StatusFailed
				res.Error = e
				failResult(cmd, ws, res)
			}
			var entry *workspace.Repo
			for i := range ws.Repos.Repos {
				if ws.Repos.Repos[i].Name == name {
					entry = &ws.Repos.Repos[i]
					break
				}
			}
			if entry == nil {
				failRes(&output.ErrInfo{
					Code:    output.CodeRepoNotFound,
					Message: fmt.Sprintf("repo %q is not in the manifest", name),
				})
				return nil
			}
			res.Path = entry.Path
			deleted := false
			var before func(*workspace.Workspace) error
			del, _ := cmd.Flags().GetBool("delete")
			if del {
				abs := ws.AbsPath(*entry)
				_, err := os.Stat(abs)
				if err != nil && !os.IsNotExist(err) {
					failRes(deleteError(err))
					return nil
				}
				if err == nil {
					if e := checkDelete(cmd, ws, *entry); e != nil {
						failRes(e)
						return nil
					}

					if confirmed, _ := cmd.Flags().GetBool("yes"); !confirmed {
						if !output.StdinIsTerminal() {
							fail(cmd, &output.ErrInfo{
								Code:    output.CodeConfirmationRequired,
								Message: fmt.Sprintf("removing %q with --delete deletes %s", name, filepath.ToSlash(abs)),
								Hint:    "pass --yes to confirm",
							})
							return nil
						}
						fmt.Fprintf(os.Stderr, "delete %s? [y/N] ", palette(ws).Red(filepath.ToSlash(abs)))
						line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
						if a := strings.TrimSpace(line); !strings.EqualFold(a, "y") && !strings.EqualFold(a, "yes") {
							if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
								fmt.Println(palette(ws).Dim("aborted"))
							}
							res.Status = output.StatusSkipped
							res.Detail = map[string]any{"reason": "aborted"}
							finish(cmd, ws, []output.Result{res})
							return nil
						}
					}
					before = func(current *workspace.Workspace) error {
						if e := checkDelete(cmd, current, *entry); e != nil {
							return errors.New(e.Message)
						}
						root, err := os.OpenRoot(current.Root)
						if err != nil {
							return err
						}
						defer func() { _ = root.Close() }()
						if err := root.RemoveAll(filepath.FromSlash(entry.Path)); err != nil {
							return err
						}
						deleted = true
						return nil
					}
				}
			}
			if _, removed, err := workspace.RemoveRepoChecked(ws.Root, name, before); err != nil {
				var loadErr *workspace.LoadError
				if !errors.As(err, &loadErr) {
					failRes(deleteError(err))
					return nil
				}
				fail(cmd, &output.ErrInfo{Code: loadErr.Code, Message: loadErr.Message, Hint: loadErr.Hint})
				return nil
			} else if !removed {
				failRes(&output.ErrInfo{
					Code:    output.CodeRepoNotFound,
					Message: fmt.Sprintf("repo %q is not in the manifest", name),
				})
				return nil
			}
			res.Status = output.StatusOK
			res.Detail = map[string]any{"deleted": deleted}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				line := "removed " + name
				switch {
				case deleted:
					line += fmt.Sprintf(" (deleted %s)", filepath.ToSlash(res.Path))
				case del:
					line += " (no checkout on disk)"
				default:
					line += fmt.Sprintf(" (checkout kept at %s)", filepath.ToSlash(res.Path))
				}
				fmt.Println(line)
			}
			finish(cmd, ws, []output.Result{res})
			return nil
		},
	}
	cmd.Flags().Bool("delete", false, "also delete the checkout directory (must be a git checkout)")
	cmd.Flags().Bool("yes", false, "confirm deletion without prompting (with --delete)")
	return cmd
}

func deleteError(err error) *output.ErrInfo {
	return &output.ErrInfo{Code: output.CodeRepoDeleteFailed, Message: err.Error(), Hint: "run without --delete to keep files on disk"}
}

func checkDelete(cmd *cobra.Command, ws *workspace.Workspace, entry workspace.Repo) *output.ErrInfo {
	if err := checkDeletePath(ws, entry); err != nil {
		return deleteError(err)
	}
	dir := ws.AbsPath(entry)
	if !gitrun.IsGitRepo(cmd.Context(), dir) {
		return &output.ErrInfo{Code: output.CodeNotCloned, Message: fmt.Sprintf("%s is not a checkout root", filepath.ToSlash(dir))}
	}
	return verifyOrigin(cmd, ws, entry)
}

func checkDeletePath(ws *workspace.Workspace, entry workspace.Repo) error {
	root, err := filepath.EvalSymlinks(ws.Root)
	if err != nil {
		return err
	}
	target, err := filepath.EvalSymlinks(ws.AbsPath(entry))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return fmt.Errorf("refusing to delete %s: expected a directory strictly inside the workspace", target)
	}
	matched := false
	for _, other := range ws.Repos.Repos {
		if other.Name == entry.Name {
			matched = entry.Path == other.Path && entry.ResolvedURL == other.ResolvedURL
			continue
		}
		path := ws.AbsPath(other)
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if containsPath(ws.AbsPath(entry), path) || containsPath(target, resolved) {
			return fmt.Errorf("refusing to delete %s: contains registered repo %q", target, other.Name)
		}
	}
	if !matched {
		return errors.New("manifest entry changed; retry the command")
	}
	return nil
}

func containsPath(parent, child string) bool {
	sub, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(sub)
}
