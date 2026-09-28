package nodecli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/node"
	"barista/internal/output"
)

func setDefaultCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "set-default <name>",
		ValidArgsFunction: comp.Fn(comp.NodeNames),
		Short:             "Set the user-level default Node.js installation (workspace override: barista node use)",
		Long:              "Set the user-level default Node.js in ~/.barista/node.json, applied when no --node flag, version file or workspace override matched. No workspace or network needed.",
		Annotations: map[string]string{doc.DetailKey: "Set the user-level default Node.js in ~/.barista/node.json; it applies when no --node flag, no\n" +
			".node-version/.nvmrc file and no workspace override matched (see the resolution chain in\n" +
			"\"barista node --help\"). No workspace or network is needed, and nothing is prompted.\n" +
			"Takes an exact registered name, validated as [a-z0-9][a-z0-9._-]*; an unregistered name fails\n" +
			"with NODE_NOT_FOUND (exit 1).\n" +
			"To override the default for a single workspace instead, use: barista node use <name|version>\n" +
			"(writes .barista/properties.json \"node\")."},
		Example: `  barista node set-default node-22.14.0
  barista node list   # shows default:user on that entry`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			if !node.ValidName(args[0]) {
				return fmt.Errorf("invalid node name %q (want [a-z0-9][a-z0-9._-]*)", args[0])
			}
			return nil
		},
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
			entry, e := reg.SetDefault(name)
			if e != nil {
				failResult(cmd, p, output.Result{Name: name, Action: "set-default", Status: output.StatusFailed, Error: e})
				return nil
			}
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res := output.Result{
				Name:   name,
				Path:   filepath.ToSlash(entry.Path),
				Status: output.StatusOK,
				Action: "set-default",
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				fmt.Printf("default set to %s\n", p.Cyan(name))
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
}
