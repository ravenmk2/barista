package gradlecli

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
		Short:             "Set the JDK used to run Gradle (resolved against the jdk registry)",
		Long:              "Pin the JDK used to run Gradle: the spec (a registered JDK name or a major version) is resolved against the jdk registry and stored in ~/.barista/gradle.json. Requires a registered JDK; --jdk, .java-version and workspace/repo properties all override the pin.",
		Annotations: map[string]string{doc.DetailKey: "Pin the JDK used to run Gradle: the spec is resolved against the jdk registry and stored\n" +
			"in ~/.barista/gradle.json (jdk field). Accepts a registered JDK name or a major version\n" +
			"(resolved via jdk defaults, else the highest registered of that major).\n" +
			"The pin feeds only the jdk dimension of the gradle executor; --jdk, .java-version, repo\n" +
			"properties and the workspace jdk property all override it. Re-running overwrites the pin.\n" +
			"Requires a registered JDK, see: barista jdk list."},
		Example: `  barista gradle set-jdk 17
  barista gradle set-jdk temurin21`,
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
				fmt.Printf("jdk for gradle set to %s (%s %s)\n", p.Cyan(spec), jdkEntry.Name, jdkEntry.Version)
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
}
