package nodecli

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
		ValidArgsFunction: comp.Fn(comp.NodeNames),
		Short:             "Unregister a Node.js installation (keeps files on disk)",
		Long:              "Unregister a Node.js installation from ~/.barista/node.json by exact registry name, keeping the files on disk. No network needed.",
		Annotations: map[string]string{doc.DetailKey: "Unregister a Node.js installation from ~/.barista/node.json by exact registry name; the files\n" +
			"on disk are kept, and nothing is downloaded or prompted. Version specs are not resolved here —\n" +
			"pass a registered name (see: barista node list).\n" +
			"If the removed entry was the user-level default, the default is cleared (json detail\n" +
			"clearedDefault). Removing an unknown name fails with NODE_NOT_FOUND (exit 1).\n" +
			"To also delete a barista-installed copy from disk, use: barista node uninstall <name>."},
		Example: `  barista node remove node-22.14.0
  barista node remove node-22.14.0 --json`,
		Args: cobra.ExactArgs(1),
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
