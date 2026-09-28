package mavencli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/maven"
	"barista/internal/output"
)

func setDefaultCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "set-default <name>",
		ValidArgsFunction: comp.Fn(comp.MavenNames),
		Short:             "Set the default Maven installation",
		Long:              "Set the default Maven installation, used whenever no name or version is given. Takes an exact registered name; --scope workspace requires running inside a workspace.",
		Annotations: map[string]string{doc.DetailKey: "Set the default Maven installation, used whenever no name or version is given (barista mvn, barista maven which with no argument). The name must be an exact registered name.\n" +
			"--scope user (default) writes ~/.barista/maven.json; --scope workspace writes maven.default into <workspace>/.barista/properties.json, which overrides the user default for commands run inside that workspace — this requires running inside a workspace.\n" +
			"Idempotent: setting the same value again succeeds. Unknown names fail with MAVEN_NOT_FOUND."},
		Example: `  barista maven set-default maven-3.9.11
  barista maven set-default maven-3.9.11 --scope workspace`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			if !maven.ValidName(args[0]) {
				return fmt.Errorf("invalid maven name %q (want [a-z0-9][a-z0-9._-]*)", args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			scope, ok := scopeOf(cmd)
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
			res := output.Result{
				Name:   name,
				Path:   filepath.ToSlash(entry.Path),
				Status: output.StatusOK,
				Action: "set-default",
				Detail: map[string]any{"scope": scope},
			}
			if scope == "workspace" {
				if !writeWorkspaceProperty(cmd, "maven.default", name) {
					return nil
				}
			} else if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				fmt.Printf("default set to %s [%s]\n", p.Cyan(name), scope)
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
	addScopeFlag(cmd)
	return cmd
}
