package nodecli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/node"
	"barista/internal/output"
	"barista/internal/workspace"
)

func addCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add <path>",
		Short: "Register an installed Node.js (runs node --version to read the version)",
		Long:  "Register an existing Node.js installation (for example one you unpacked yourself) in the user-level registry ~/.barista/node.json, probing the version by running \"node --version\". No workspace or network needed.",
		Annotations: map[string]string{doc.DetailKey: "Register an existing Node.js installation (for example one you unpacked yourself) in the\n" +
			"user-level registry ~/.barista/node.json; no workspace or network access is needed.\n" +
			"The version is probed by running \"node --version\" in a subprocess, so the path must be a real\n" +
			"installation root (node.exe on Windows, bin/node elsewhere).\n" +
			"Registers as node-<version> by default; --name overrides it (a name must not look like a version).\n" +
			"Re-adding the same name fails with NODE_EXISTS; registering the same path under a second name is\n" +
			"allowed and reported as samePathAs in the JSON detail. --default also sets the user-level default.\n" +
			"To download and register a distribution instead, use: barista node install <version>."},
		Example: `  barista node add ~/tools/node-v22.14.0-linux-x64
  barista node add ~/tools/node-v22.14.0-linux-x64 --name my-node --default`,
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
			path := workspace.ExpandHome(args[0])
			res := output.Result{Action: "add"}
			failRes := func(e *output.ErrInfo) {
				res.Status = output.StatusFailed
				res.Error = e
				failResult(cmd, p, res)
			}
			info, e := node.Probe(path)
			if e != nil {
				res.Path = filepath.ToSlash(path)
				failRes(e)
				return nil
			}
			name, _ := cmd.Flags().GetString("name")
			if name == "" {
				name = autoName(reg, info.Version)
			} else if e := customNameError(name); e != nil {
				failRes(e)
				return nil
			}
			res.Name = name
			res.Path = filepath.ToSlash(info.Home)
			if e := reg.Add(node.Entry{Name: name, Version: info.Version, Path: info.Home}); e != nil {
				failRes(e)
				return nil
			}
			setDefault, _ := cmd.Flags().GetBool("default")
			if setDefault {
				_, _ = reg.SetDefault(name)
			}
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res.Status = output.StatusOK
			res.Detail = map[string]any{
				"version": info.Version,
				"managed": false,
			}
			if setDefault {
				res.Detail["default"] = true
			}
			for _, other := range reg.Installations {
				if other.Name != name && other.Path == info.Home {
					res.Detail["samePathAs"] = other.Name
					break
				}
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				line := fmt.Sprintf("added %s (%s) at %s", p.Cyan(name), info.Version, filepath.ToSlash(info.Home))
				if setDefault {
					line += " (default)"
				}
				fmt.Println(line)
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
	cmd.Flags().String("name", "", "register under this name (default: node-<version> from the probed version)")
	cmd.Flags().Bool("default", false, "set as the default node")
	return cmd
}
