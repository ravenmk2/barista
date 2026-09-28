package gradlecli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/gradle"
	"barista/internal/output"
)

func uninstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "uninstall <name>",
		ValidArgsFunction: comp.Fn(comp.GradleNames),
		Short:             "Delete a barista-installed Gradle from disk and unregister it",
		Long:              "Delete a barista-managed Gradle copy from disk and unregister it; only managed entries qualify. Deletion always asks first on a TTY; non-TTY runs require --yes.",
		Annotations: map[string]string{doc.DetailKey: "Delete a barista-managed Gradle copy (<install-dir>/<name>) from disk and unregister it.\n" +
			"Only managed entries qualify; anything else fails with GRADLE_NOT_MANAGED (use remove\n" +
			"to just unregister). If the entry was the default, the default is cleared.\n" +
			"Deletion always asks first: a TTY must answer y to \"delete <dir>? [y/N]\"; in non-TTY\n" +
			"runs the command fails with CONFIRMATION_REQUIRED (exit 2) unless --yes is given.\n" +
			"If the files are already gone, the entry is still unregistered (\"files already gone\")."},
		Example: `  barista gradle uninstall gradle-8.10.2 --yes
  barista gradle uninstall gradle-9.0.1`,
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
					Code:    output.CodeGradleNotFound,
					Message: fmt.Sprintf("gradle %q is not registered", name),
				})
				return nil
			}
			res.Path = filepath.ToSlash(entry.Path)
			if !entry.Managed {
				failRes(&output.ErrInfo{
					Code:    output.CodeGradleNotManaged,
					Message: fmt.Sprintf("gradle %q was not installed by barista", name),
					Hint:    "to unregister without deleting files, run: barista gradle remove " + name,
				})
				return nil
			}
			root, err := gradle.InstallDir(reg.InstallDir)
			if err != nil {
				fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
				return nil
			}
			managedDir := filepath.Join(root, name)
			rel, err := filepath.Rel(managedDir, entry.Path)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				failRes(&output.ErrInfo{
					Code:    output.CodeGradleNotManaged,
					Message: fmt.Sprintf("registered path %s escapes the managed install dir", filepath.ToSlash(entry.Path)),
					Hint:    "fix gradle.json manually or run: barista gradle remove " + name,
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
				failRes(&output.ErrInfo{Code: output.CodeGradleUninstallFailed, Message: err.Error()})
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
