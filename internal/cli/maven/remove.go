package mavencli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/output"
)

func removeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "remove <name>",
		ValidArgsFunction: comp.Fn(comp.MavenNames),
		Short:             "Unregister a Maven installation (keeps files on disk)",
		Long:              "Unregister a Maven installation by exact registered name, keeping its files on disk. No confirmation prompt; to also delete a managed install from disk, use uninstall.",
		Annotations: map[string]string{doc.DetailKey: "Unregister a Maven installation by exact registered name (no fuzzy version resolution — list shows the names). Unknown names fail with MAVEN_NOT_FOUND (exit 1).\n" +
			"No confirmation prompt; files on disk are kept. If the removed entry was the default, the default is cleared too (JSON detail clearedDefault).\n" +
			"To also delete a barista-managed install from disk, use uninstall."},
		Example: `  barista maven remove maven-3.9.11`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			name := args[0]
			reg, regPath, ok := loadRegistry(cmd)
			if !ok {
				return nil
			}
			entry, clearedDefault, e := reg.Remove(name)
			if e != nil {
				failResult(cmd, p, output.Result{Name: name, Action: "remove", Status: output.StatusFailed, Error: e})
				return nil
			}
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res := output.Result{
				Name:   name,
				Path:   filepath.ToSlash(entry.Path),
				Status: output.StatusOK,
				Action: "remove",
			}
			if clearedDefault {
				res.Detail = map[string]any{"clearedDefault": true}
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				line := "removed " + p.Cyan(name)
				if clearedDefault {
					line += " (cleared default)"
				}
				fmt.Println(line)
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
}
