package nodecli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/node"
	"barista/internal/output"
)

func whichCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "which [name|version]",
		ValidArgsFunction: comp.Fn(comp.NodeSpecs),
		Short:             "Resolve a Node.js installation by name, version (progressively widened), or the effective default",
		Long:              "Resolve which registered installation a spec selects and print it as a JSON envelope. Read-only; no network and never prompts.",
		Annotations: map[string]string{doc.DetailKey: "Resolve which registered installation a spec selects and print it as a JSON envelope on stdout —\n" +
			"which always prints JSON, with or without --json. Read-only; no network, never prompts.\n" +
			"With an argument, resolution tries an exact registry name, then an exact version (leading v\n" +
			"optional), then progressively widened numeric prefixes (22.14 -> newest 22.14.x, 22 -> newest\n" +
			"22.x); detail.source reports name, version or prefix.\n" +
			"Without an argument, the effective default is resolved: the workspace properties \"node\" override\n" +
			"the user-level default from node.json (source default:workspace or default:user).\n" +
			"A spec or default that resolves to nothing exits 1. For scripting, \"barista node path\" prints\n" +
			"just the home path without a trailing newline."},
		Example: `  barista node which 22
  barista node which
  barista node which 22.14 --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pathOnly, _ := cmd.Flags().GetBool("pathonly")
			runResolve(cmd, firstArg(args), pathOnly)
			return nil
		},
	}
	cmd.Flags().Bool("pathonly", false, "print only the node home path, without a trailing newline")
	return cmd
}

func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

func pathCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "path [name|version]",
		ValidArgsFunction: comp.Fn(comp.NodeSpecs),
		Short:             "Print the resolved node home path (shortcut for: which --pathonly)",
		Long:              "Print the resolved node home path without a trailing newline — a scripting shortcut for \"barista node which --pathonly\". Same resolution chain and exit codes as \"barista node which\".",
		Annotations: map[string]string{doc.DetailKey: "Print the resolved node home path without a trailing newline — a scripting shortcut for\n" +
			"\"barista node which --pathonly\". Same resolution chain and exit codes as \"barista node which\"\n" +
			"(exit 1 when nothing matches), but the output is always the bare path, never the JSON envelope,\n" +
			"and errors go to stderr only."},
		Example: `  export NODE_HOME="$(barista node path 22)"`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runResolve(cmd, firstArg(args), true)
			return nil
		},
	}
}

func homeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "home [name|version]",
		ValidArgsFunction: comp.Fn(comp.NodeSpecs),
		Short:             "Print the resolved node home path (same as: path)",
		Long:              "Same as \"barista node path\": print the resolved node home path without a trailing newline.",
		Annotations: map[string]string{doc.DetailKey: "Same as \"barista node path\": print the resolved node home path without a trailing newline.\n" +
			"See \"barista node which --help\" for the resolution chain and exit codes."},
		Example: `  cd "$(barista node home 22)"`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runResolve(cmd, firstArg(args), true)
			return nil
		},
	}
}

func runResolve(cmd *cobra.Command, arg string, pathOnly bool) {
	*exitCode = 0
	reg, _, ok := loadRegistry(cmd)
	if !ok {
		return
	}
	var entry *node.Entry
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
