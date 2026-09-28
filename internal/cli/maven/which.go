package mavencli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/maven"
	"barista/internal/output"
)

func whichCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "which [name|version]",
		ValidArgsFunction: comp.Fn(comp.MavenSpecs),
		Short:             "Resolve a Maven installation by name, version (progressively widened), or the effective default",
		Long:              "Resolve which registered Maven a name or version spec picks and print it as JSON. With no argument, resolves the effective default.",
		Annotations: map[string]string{doc.DetailKey: "Resolve which registered Maven a spec picks and print it. With no argument, resolves the effective default (workspace maven.default overrides the user maven.json default).\n" +
			"Resolution: exact name, then exact version, then a progressively widened numeric prefix (3.9.11 > 3.9.* > 3.*) taking the highest version; no match exits 1 with MAVEN_NOT_FOUND.\n" +
			"Output is always the JSON envelope (independent of --json): detail carries version, managed and the resolution source (name, version, prefix, or default:<scope>).\n" +
			"path and home are the script-friendly form: they print only the home path, without a trailing newline, and print nothing to stdout on failure."},
		Example: `  barista maven which
  barista maven which 3.9
  barista maven path 3.9`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pathOnly, _ := cmd.Flags().GetBool("pathonly")
			runResolve(cmd, firstArg(args), pathOnly)
			return nil
		},
	}
	cmd.Flags().Bool("pathonly", false, "print only the maven home path, without a trailing newline")
	return cmd
}

func pathCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "path [name|version]",
		ValidArgsFunction: comp.Fn(comp.MavenSpecs),
		Short:             "Print the resolved maven home path (shortcut for: which --pathonly)",
		Long:              "Print only the resolved Maven home path, with no trailing newline. Machine-friendly, e.g. export MAVEN_HOME=$(barista maven path).",
		Annotations: map[string]string{doc.DetailKey: "Print only the resolved maven home path — no trailing newline, no JSON envelope. Resolution and exit codes are identical to which (name > exact version > widened prefix; no argument resolves the effective default; failure exits 1 with nothing on stdout).\n" +
			"Machine-friendly, e.g. export MAVEN_HOME=$(barista maven path)."},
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
		ValidArgsFunction: comp.Fn(comp.MavenSpecs),
		Short:             "Print the resolved maven home path (same as: path)",
		Long:              "Identical to path: print the resolved Maven home path with no trailing newline (see which for the JSON form).",
		Annotations:       map[string]string{doc.DetailKey: "Identical to path: print the resolved maven home path with no trailing newline (see which for the JSON form and the full resolution rules). Failure exits 1 with nothing on stdout."},
		Args:              cobra.MaximumNArgs(1),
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
	var entry *maven.Entry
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
