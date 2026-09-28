package nodecli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/node"
	"barista/internal/output"
)

func uninstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "uninstall <name>",
		ValidArgsFunction: comp.Fn(comp.NodeNames),
		Short:             "Delete a barista-installed Node.js from disk and unregister it",
		Long:              "Delete a barista-managed Node.js installation from disk (the whole <install-dir>/<name> directory) and unregister it by exact registry name. No network access; scripts must pass --yes on non-TTY.",
		Annotations: map[string]string{doc.DetailKey: "Delete a barista-managed Node.js installation from disk (the whole <install-dir>/<name> directory)\n" +
			"and unregister it; takes an exact registry name, no network access.\n" +
			"Refuses unmanaged registrations (NODE_NOT_MANAGED, exit 1 — unregister them with:\n" +
			"barista node remove to keep the files) and entries whose path escapes the managed install dir.\n" +
			"Confirmation: on a TTY you are asked \"delete ...? [y/N]\" and any answer other than y/yes aborts\n" +
			"as skipped (exit 0). Non-TTY runs never prompt: without --yes they fail with\n" +
			"CONFIRMATION_REQUIRED (exit 2), so scripts must pass --yes.\n" +
			"Idempotent: if the files were already deleted, the command still unregisters and succeeds,\n" +
			"reporting \"files already gone\". If the entry was the default, it is cleared (--json detail keys:\n" +
			"deleted, clearedDefault)."},
		Example: `  barista node uninstall node-22.14.0 --yes
  barista node uninstall node-22.14.0   # TTY asks: delete ...? [y/N]`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			reg, regPath, ok := loadRegistry(cmd)
			if !ok {
				return nil
			}
			name := args[0]
			res := output.Result{Name: name, Action: "uninstall"}
			failRes := func(e *output.ErrInfo) {
				res.Status = output.StatusFailed
				res.Error = e
				failResult(cmd, p, res)
			}
			entry := reg.Find(name)
			if entry == nil {
				failRes(&output.ErrInfo{
					Code:    output.CodeNodeNotFound,
					Message: fmt.Sprintf("node %q is not registered", name),
				})
				return nil
			}
			res.Path = filepath.ToSlash(entry.Path)
			if !entry.Managed {
				failRes(&output.ErrInfo{
					Code:    output.CodeNodeNotManaged,
					Message: fmt.Sprintf("node %q was not installed by barista", name),
					Hint:    "to unregister without deleting files, run: barista node remove " + name,
				})
				return nil
			}
			root, err := node.InstallDir(reg.InstallDir)
			if err != nil {
				fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
				return nil
			}
			managedDir := filepath.Join(root, name)
			rel, err := filepath.Rel(managedDir, entry.Path)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				failRes(&output.ErrInfo{
					Code:    output.CodeNodeNotManaged,
					Message: fmt.Sprintf("registered path %s escapes the managed install dir", filepath.ToSlash(entry.Path)),
					Hint:    "fix node.json manually or run: barista node remove " + name,
				})
				return nil
			}
			confirmed, _ := cmd.Flags().GetBool("yes")
			if !confirmed {
				if !output.StdinIsTerminal() {
					fail(cmd, &output.ErrInfo{
						Code:    output.CodeConfirmationRequired,
						Message: fmt.Sprintf("uninstalling %q deletes %s", name, filepath.ToSlash(managedDir)),
						Hint:    "pass --yes to confirm",
					})
					return nil
				}
				fmt.Fprintf(os.Stderr, "delete %s? [y/N] ", p.Red(filepath.ToSlash(managedDir)))
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if a := strings.TrimSpace(line); !strings.EqualFold(a, "y") && !strings.EqualFold(a, "yes") {
					fmt.Println(p.Dim("aborted"))
					res.Status = output.StatusSkipped
					res.Detail = map[string]any{"reason": "aborted"}
					finish(cmd, []output.Result{res})
					return nil
				}
			}
			gone := false
			if _, err := os.Stat(managedDir); os.IsNotExist(err) {
				gone = true
			}
			if err := os.RemoveAll(managedDir); err != nil {
				failRes(&output.ErrInfo{Code: output.CodeNodeUninstallFailed, Message: err.Error()})
				return nil
			}
			_, clearedDefault, _ := reg.Remove(name)
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res.Status = output.StatusOK
			res.Detail = map[string]any{"deleted": !gone}
			if clearedDefault {
				res.Detail["clearedDefault"] = true
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				line := "uninstalled " + p.Cyan(name)
				if gone {
					line += " (files already gone)"
				} else {
					line += fmt.Sprintf(" (deleted %s)", filepath.ToSlash(managedDir))
				}
				if clearedDefault {
					line += " (cleared default)"
				}
				fmt.Println(line)
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
	cmd.Flags().Bool("yes", false, "confirm deletion without prompting")
	return cmd
}
