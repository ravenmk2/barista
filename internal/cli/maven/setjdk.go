package mavencli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/output"
)

func setJdkCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "set-jdk <major|name>",
		ValidArgsFunction: comp.Fn(comp.JdkSpecs),
		Short:             "Set the JDK used to run Maven (resolved against the jdk registry)",
		Long:              "Pin the JDK used to run Maven, resolved against the jdk registry. The spec is stored at user level in ~/.barista/maven.json; it is only a fallback that --jdk and workspace properties override.",
		Annotations: map[string]string{doc.DetailKey: "Pin the JDK used to run Maven. The spec (a jdk registry name or major version, e.g. 17 or temurin17) is resolved against the jdk registry; the spec you typed is stored in ~/.barista/maven.json (user level only).\n" +
			"An unresolvable spec fails with JDK_NOT_FOUND (exit 1); list candidates with barista jdk list.\n" +
			"This is only a fallback: --jdk, a repo properties jdk and the workspace jdk property all override it (see barista mvn). For a workspace-level JDK, use barista jdk use. Idempotent."},
		Example: `  barista maven set-jdk 17
  barista maven set-jdk temurin21`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			spec := args[0]
			jdkEntry, e := resolveJdkSpec(cmd, spec)
			if e != nil {
				failResult(cmd, p, output.Result{Name: spec, Action: "set-jdk", Status: output.StatusFailed, Error: e})
				return nil
			}
			reg, regPath, ok := loadRegistry(cmd)
			if !ok {
				return nil
			}
			reg.SetJdk(spec)
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res := output.Result{
				Name:   spec,
				Status: output.StatusOK,
				Action: "set-jdk",
				Detail: map[string]any{
					"resolved": map[string]any{
						"name":    jdkEntry.Name,
						"version": jdkEntry.Version,
						"path":    filepath.ToSlash(jdkEntry.Path),
					},
				},
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				fmt.Printf("jdk for maven set to %s (%s %s)\n", p.Cyan(spec), jdkEntry.Name, jdkEntry.Version)
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
}
