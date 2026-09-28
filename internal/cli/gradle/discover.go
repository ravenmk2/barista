package gradlecli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/gradle"
	"barista/internal/jdk"
	"barista/internal/output"
)

func discoverCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "discover",
		Short: "Discover installed Gradles (GRADLE_HOME env, sdkman, brew, scoop, system locations, PATH) and register them",
		Long:  "Scan well-known locations (GRADLE_HOME, sdkman, brew, scoop, system install dirs, PATH) and register every Gradle that is not already registered. Probing is pure filesystem work: no subprocess, no network and no java required, so rerunning is safe.",
		Annotations: map[string]string{doc.DetailKey: "Scan well-known locations and register every Gradle that is not already registered\n" +
			"(matched by path). Candidates come from the GRADLE_HOME environment variable, sdkman, brew,\n" +
			"scoop, system install locations (/opt/gradle*, /usr/local/gradle*, C:\\Gradle*,\n" +
			"C:\\Program Files\\Gradle*) and a gradle binary found on PATH.\n" +
			"Probing is pure filesystem work: no subprocess, no network and no java required, so the\n" +
			"scan runs serially. Rerunning is safe, already-registered homes are skipped.\n" +
			"Text output prints one line per candidate plus a summary count; --json adds detail keys\n" +
			"version and source on registered entries."},
		Example: `  barista gradle discover
  barista gradle list`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			reg, regPath, ok := loadRegistry(cmd)
			if !ok {
				return nil
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			cands := gradle.DiscoverCandidates()
			if len(cands) == 0 {
				if !jsonOut {
					fmt.Println("no Gradle candidates found")
				}
				finish(cmd, []output.Result{})
				return nil
			}
			results := make([]output.Result, 0, len(cands))
			registered, skipped, failed := 0, 0, 0
			for _, c := range cands {
				res := output.Result{
					Name:   filepath.ToSlash(c.Path),
					Path:   filepath.ToSlash(c.Path),
					Action: "discover",
				}
				info, e := gradle.Probe(c.Path)
				if e != nil {
					res.Status = output.StatusSkipped
					res.Error = e
					skipped++
					results = append(results, res)
					continue
				}
				if name := registeredAs(reg, info.Home); name != "" {
					res.Status = output.StatusSkipped
					res.Detail = map[string]any{"reason": "alreadyRegistered", "as": name}
					skipped++
					results = append(results, res)
					continue
				}
				name := autoName(reg, info.Version)
				if e := reg.Add(gradle.Entry{Name: name, Version: info.Version, Path: info.Home}); e != nil {
					res.Status = output.StatusFailed
					res.Error = e
					failed++
					results = append(results, res)
					continue
				}
				registered++
				res.Name = name
				res.Path = filepath.ToSlash(info.Home)
				res.Status = output.StatusOK
				res.Detail = map[string]any{
					"version": info.Version,
					"source":  c.Source,
				}
				results = append(results, res)
			}
			if registered > 0 && !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			if !jsonOut {
				for _, res := range results {
					switch {
					case res.Status == output.StatusOK:
						fmt.Printf("%s %s (%v) at %s [%v]\n", p.Green("registered"), p.Cyan(res.Name), res.Detail["version"], res.Path, res.Detail["source"])
					case res.Status == output.StatusFailed:
						fmt.Println(p.Red(fmt.Sprintf("%-10s %s (%s)", res.Status, res.Name, res.Error.Message)))
					case res.Error != nil:
						fmt.Println(p.Dim(fmt.Sprintf("%-10s %s (%s)", res.Status, res.Name, res.Error.Message)))
					default:
						fmt.Println(p.Dim(fmt.Sprintf("%-10s %s (already registered as %q)", res.Status, res.Name, res.Detail["as"])))
					}
				}
				seg := func(v int, label string, style func(string) string) string {
					t := fmt.Sprintf("%d %s", v, label)
					if v > 0 {
						return style(t)
					}
					return p.Dim(t)
				}
				var line string
				if registered == len(results) {
					line = p.Green(fmt.Sprintf("%d candidates: %d registered", len(results), registered)) +
						p.Dim(fmt.Sprintf(", %d skipped, %d failed", skipped, failed))
				} else {
					line = fmt.Sprintf("%d candidates: ", len(results)) +
						seg(registered, "registered", p.Green) + ", " +
						seg(skipped, "skipped", p.Yellow) + ", " +
						seg(failed, "failed", p.Red)
				}
				fmt.Println(line)
			}
			finish(cmd, results)
			return nil
		},
	}
}

func registeredAs(reg *gradle.Registry, home string) string {
	for _, e := range reg.Installations {
		if jdk.SamePath(e.Path, home) {
			return e.Name
		}
	}
	return ""
}
