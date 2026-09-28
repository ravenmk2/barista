package gradlecli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gradle"
	"barista/internal/output"
	"barista/internal/workspace"
)

func addCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add <path>",
		Short: "Register an installed Gradle (reads the version from lib/gradle-core-*.jar)",
		Long:  "Register an existing Gradle installation in the user registry (~/.barista/gradle.json). No workspace is needed and nothing hits the network; the version is probed from lib/gradle-core-*.jar without running Gradle.",
		Annotations: map[string]string{doc.DetailKey: "Register an existing Gradle installation in the user registry (~/.barista/gradle.json).\n" +
			"No workspace is needed and nothing hits the network; the version is probed from\n" +
			"lib/gradle-core-*.jar (falling back to lib/gradle-launcher-*.jar) without running Gradle.\n" +
			"The name defaults to gradle-<version> (suffixed -1, -2, ... when taken); --name overrides\n" +
			"it and must not look like a version. --default also makes it the default.\n" +
			"Fails with GRADLE_EXISTS when the name is already taken; files on disk are never touched.\n" +
			"Registering a home that is already registered under another name succeeds (detail samePathAs)."},
		Example: `  barista gradle add /opt/gradle-8.10.2
  barista gradle add ~/gradle-9.0.1 --name g9 --default`,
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
			info, e := gradle.Probe(path)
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
			if e := reg.Add(gradle.Entry{Name: name, Version: info.Version, Path: info.Home}); e != nil {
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
	cmd.Flags().String("name", "", "register under this name (default: gradle-<version> from the probed version)")
	cmd.Flags().Bool("default", false, "set as the default gradle")
	return cmd
}
