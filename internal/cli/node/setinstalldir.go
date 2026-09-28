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

func setInstallDirCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set-install-dir <path>",
		Short: "Set the managed Node.js install root (node.json installDir); --reset restores the builtin default",
		Long:  "Set the root directory that \"barista node install\" unpacks distributions into, stored as installDir in ~/.barista/node.json; --reset restores the builtin default. No workspace or network needed.",
		Annotations: map[string]string{doc.DetailKey: "Set the root directory that \"barista node install\" unpacks distributions into, stored as installDir\n" +
			"in ~/.barista/node.json; no workspace or network is needed.\n" +
			"The path must be absolute (~ is expanded); a relative path is a configuration error (exit 2).\n" +
			"--reset clears the setting and restores the builtin default ~/.barista/toolchains/node; it takes\n" +
			"no argument.\n" +
			"Existing installations are not moved, and \"barista node uninstall\" locates managed files under\n" +
			"the current install dir — change it before installing, not after.\n" +
			"Text output confirms the new directory; --json detail keys: value, source (user or builtin)."},
		Example: `  barista node set-install-dir ~/toolchains/node
  barista node set-install-dir --reset`,
		Args: func(cmd *cobra.Command, args []string) error {
			reset, _ := cmd.Flags().GetBool("reset")
			if reset && len(args) > 0 {
				return fmt.Errorf("--reset does not take a <path> argument")
			}
			if !reset {
				return cobra.ExactArgs(1)(cmd, args)
			}
			return nil
		},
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
			res := output.Result{Name: "installDir", Action: "set-install-dir"}
			if reset, _ := cmd.Flags().GetBool("reset"); reset {
				reg.InstallDir = ""
				if !saveRegistry(cmd, reg, regPath) {
					return nil
				}
				def, err := node.DefaultInstallDir()
				if err != nil {
					fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
					return nil
				}
				res.Status = output.StatusOK
				res.Detail = map[string]any{"value": filepath.ToSlash(def), "source": "builtin"}
				if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
					fmt.Printf("install dir reset to builtin default %s\n", p.Cyan(filepath.ToSlash(def)))
				}
				finish(cmd, []output.Result{res})
				return nil
			}
			dir := workspace.ExpandHome(args[0])
			if !filepath.IsAbs(dir) {
				fail(cmd, &output.ErrInfo{
					Code:    output.CodeConfigError,
					Message: fmt.Sprintf("install dir %q must be an absolute path (~ allowed)", args[0]),
				})
				return nil
			}
			reg.InstallDir = dir
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res.Status = output.StatusOK
			res.Path = filepath.ToSlash(dir)
			res.Detail = map[string]any{"value": filepath.ToSlash(dir), "source": "user"}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				fmt.Printf("install dir set to %s\n", p.Cyan(filepath.ToSlash(dir)))
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
	cmd.Flags().Bool("reset", false, "clear installDir and restore the builtin default (~/.barista/toolchains/node)")
	return cmd
}
