package jdkcli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/output"
)

func whichCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "which <major|name>",
		ValidArgsFunction: comp.Fn(comp.JdkSpecs),
		Short:             "Resolve a JDK by major version (default first, else latest) or by exact name",
		Long:              "Resolve <major|name> against the registry: a number picks the default registered for that major (set via \"jdk set-default\"), else the highest version of that major; any other argument is an exact name lookup.",
		Annotations: map[string]string{doc.DetailKey: "Resolve <major|name> against the registry: a number picks the default registered for that major (set via \"jdk set-default\"), else the highest version of that major; any other argument is an exact name lookup.\n" +
			"By default prints the JSON envelope on stdout (detail keys: major, version, managed, source — default, latest or name). Exit 1 with a hint when nothing matches.\n" +
			"--pathonly prints just the JDK path with no trailing newline (same as: barista jdk path), for command substitution."},
		Example: `  barista jdk which 17
  export JAVA_HOME="$(barista jdk which --pathonly 17)"`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pathOnly, _ := cmd.Flags().GetBool("pathonly")
			runResolve(cmd, args[0], pathOnly)
			return nil
		},
	}
	cmd.Flags().Bool("pathonly", false, "print only the JDK path, without a trailing newline")
	return cmd
}

func pathCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "path <major|name>",
		ValidArgsFunction: comp.Fn(comp.JdkSpecs),
		Short:             "Print the resolved JDK path (shortcut for: which --pathonly)",
		Long:              "Shortcut for \"which --pathonly\": print the resolved JDK path without a trailing newline, for command substitution (JAVA_HOME, CI variables).",
		Annotations:       map[string]string{doc.DetailKey: "Shortcut for \"which --pathonly\": print the resolved JDK path without a trailing newline, for command substitution (JAVA_HOME, CI variables). Same resolution and exit codes as which; --json has no effect here."},
		Example: `  export JAVA_HOME="$(barista jdk path 17)"
  barista jdk path temurin21`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runResolve(cmd, args[0], true)
			return nil
		},
	}
}

func homeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "home <major|name>",
		ValidArgsFunction: comp.Fn(comp.JdkSpecs),
		Short:             "Print the resolved JDK path (same as: path)",
		Long:              "Alias of \"path\": print the resolved JDK path without a trailing newline, for command substitution.",
		Annotations:       map[string]string{doc.DetailKey: "Alias of \"path\": print the resolved JDK path without a trailing newline. Same resolution and exit codes as which; --json has no effect here."},
		Example:           `  export JAVA_HOME="$(barista jdk home 21)"`,
		Args:              cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			runResolve(cmd, args[0], true)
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
	entry, source, e := reg.Resolve(arg)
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
			"major":   entry.Major,
			"version": entry.Version,
			"managed": entry.Managed,
			"source":  source,
		},
	}
	_ = output.WriteJSON(os.Stdout, output.NewEnvelope(commandName(cmd), "", []output.Result{res}))
}
