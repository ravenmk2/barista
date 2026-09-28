package gradlecli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gradle"
	"barista/internal/output"
)

func listCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List registered Gradle installations",
		Long:    "List registered Gradle installations, marking the effective default and barista-managed entries. Reads the user registry and, opportunistically, the workspace; no network access.",
		Annotations: map[string]string{doc.DetailKey: "Print the registry as a NAME/VERSION/PATH/TAGS table.\n" +
			"Tags mark the effective default (default:user or default:workspace, the workspace\n" +
			"gradle.default property wins over gradle.json) and barista-managed entries.\n" +
			"Reads the user registry and, opportunistically, the workspace; no network access.\n" +
			"--json detail keys: version, managed, and default/defaultSource on the default entry.\n" +
			"See also: barista gradle available lists downloadable versions."},
		Example: `  barista gradle list
  barista gradle list --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			reg, _, ok := loadRegistry(cmd)
			if !ok {
				return nil
			}
			props, ok := workspaceProperties(cmd)
			if !ok {
				return nil
			}
			eff := effective(reg, props)
			results := make([]output.Result, len(reg.Installations))
			for i, e := range reg.Installations {
				detail := map[string]any{
					"version": e.Version,
					"managed": e.Managed,
				}
				if e.Name == eff.Default {
					detail["default"] = true
					detail["defaultSource"] = eff.DefaultSource
				}
				results[i] = output.Result{
					Name:   e.Name,
					Path:   filepath.ToSlash(e.Path),
					Status: output.StatusOK,
					Action: "list",
					Detail: detail,
				}
			}
			if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
				printList(reg, eff, p)
			}
			finish(cmd, results)
			return nil
		},
	}
}

func printList(reg *gradle.Registry, eff effectiveSettings, p output.Palette) {
	if len(reg.Installations) == 0 {
		fmt.Println(p.Dim("no Gradle installations registered"))
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tVERSION\tPATH\tTAGS")
	for _, e := range reg.Installations {
		var tags []string
		if e.Name == eff.Default {
			tags = append(tags, "default:"+eff.DefaultSource)
		}
		if e.Managed {
			tags = append(tags, "managed")
		}
		tag := strings.Join(tags, ",")
		if tag == "" {
			tag = "-"
		} else {
			tag = p.Yellow(tag)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Name, e.Version, filepath.ToSlash(e.Path), tag)
	}
	_ = w.Flush()
}
