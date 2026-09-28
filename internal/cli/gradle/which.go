package gradlecli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/gradle"
	"barista/internal/output"
)

func whichCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "which [name|version]",
		ValidArgsFunction: comp.Fn(comp.GradleSpecs),
		Short:             "Resolve a Gradle installation by name, version (progressively widened), or the effective default",
		Long:              "Resolve a registered Gradle installation by name, version (progressively widened) or the effective default. Default output is the JSON envelope; --pathonly prints just the home path for scripts.",
		Annotations: map[string]string{doc.DetailKey: "Resolve a registered installation: exact name first, then exact version, then the numeric\n" +
			"prefix is widened step by step (8.10.1 -> 8.10 -> 8, highest version wins). With no argument\n" +
			"the effective default resolves (workspace gradle.default > gradle.json default).\n" +
			"Default output is the JSON envelope on stdout (always JSON, even without --json) with detail\n" +
			"keys version, managed and source; --pathonly prints just the home path with no trailing\n" +
			"newline, for scripts. Resolution failure exits 1 with the error on stderr."},
		Example: `  barista gradle which
  barista gradle which 8.10
  barista gradle which gradle-9.0.1 --pathonly`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pathOnly, _ := cmd.Flags().GetBool("pathonly")
			runResolve(cmd, firstArg(args), pathOnly)
			return nil
		},
	}
	cmd.Flags().Bool("pathonly", false, "print only the gradle home path, without a trailing newline")
	return cmd
}

func pathCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "path [name|version]",
		ValidArgsFunction: comp.Fn(comp.GradleSpecs),
		Short:             "Print the resolved gradle home path (shortcut for: which --pathonly)",
		Long:              "Print the resolved gradle home path with no trailing newline; identical to \"which --pathonly\".",
		Annotations: map[string]string{doc.DetailKey: "Print the resolved gradle home path with no trailing newline; identical to\n" +
			"\"which --pathonly\". Resolution: exact name, exact version, then the numeric prefix is\n" +
			"widened (8.10 -> newest registered 8.10.x, then 8); with no argument the effective default\n" +
			"resolves (workspace gradle.default > gradle.json default). Output is raw stdout, never\n" +
			"the JSON envelope; on failure the error goes to stderr and the exit code is 1."},
		Example: `  barista gradle path 8.10
  export GRADLE_HOME=$(barista gradle path)`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runResolve(cmd, firstArg(args), true)
			return nil
		},
	}
}

func homeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "home [name|version]",
		ValidArgsFunction: comp.Fn(comp.GradleSpecs),
		Short:             "Print the resolved gradle home path (same as: path)",
		Long:              "Print the resolved gradle home path with no trailing newline; alias of path.",
		Annotations: map[string]string{doc.DetailKey: "Alias of path: print the resolved gradle home path with no trailing newline.\n" +
			"Resolution: exact name, exact version, then the numeric prefix is widened; with no argument\n" +
			"the effective default resolves (workspace gradle.default > gradle.json default). Output is\n" +
			"raw stdout, never the JSON envelope; on failure the error goes to stderr and the exit code is 1."},
		Example: `  barista gradle home
  barista gradle home 8.10`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runResolve(cmd, firstArg(args), true)
			return nil
		},
	}
}

func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

func runResolve(cmd *cobra.Command, arg string, pathOnly bool) {
	*exitCode = 0
	reg, _, ok := loadRegistry(cmd)
	if !ok {
		return
	}
	var entry *gradle.Entry
	var source string
	var e *output.ErrInfo
	if arg != "" {
		entry, source, e = reg.Resolve(arg)
	} else {
		props, ok := workspaceProperties(cmd)
		if !ok {
			return
		}
		entry, source, e = resolveEffectiveDefault(reg, effective(reg, props))
	}
	if e != nil {
		fmt.Fprintf(os.Stderr, "barista: %s: %s\n", e.Code, e.Message)
		if e.Hint != "" {
			fmt.Fprintf(os.Stderr, "hint: %s\n", e.Hint)
		}
		if !pathOnly {
			_ = output.WriteJSON(os.Stdout, output.ErrorEnvelope(commandName(cmd), e))
		}
		*exitCode = 1
		return
	}
	if pathOnly {
		fmt.Print(entry.Path)
		return
	}
	res := output.Result{
		Name:   entry.Name,
		Path:   filepath.ToSlash(entry.Path),
		Status: output.StatusOK,
		Action: "which",
		Detail: map[string]any{
			"version": entry.Version,
			"managed": entry.Managed,
			"source":  source,
		},
	}
	_ = output.WriteJSON(os.Stdout, output.NewEnvelope(commandName(cmd), "", []output.Result{res}))
}
