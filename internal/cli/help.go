package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
)

func helpCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "help [command]...",
		Short: "Show the full reference for a command",
		Long:  "Show the full reference for a command: behavior contract, error codes, output shape and examples. \"barista help\" prints the global contract.",
		Annotations: map[string]string{doc.DetailKey: "help prints the full reference of a command path (e.g. barista help jdk install), or the\n" +
			"global contract when called without arguments. Unlike --help (the short human summary rendered by\n" +
			"fang), this output carries the complete detail: idempotency, error codes, exit codes, output shape\n" +
			"and JSON detail keys. Output is plain text on stdout; --json is ignored. An unknown topic prints the\n" +
			"available sub-topics to stderr and exits 2. Agents should prefer \"barista help <command>\" over\n" +
			"parsing --help output."},
		Example: `  barista help
  barista help jdk
  barista help jdk install`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ExitCode = runHelp(os.Stdout, os.Stderr, cmd.Root(), args)
			return nil
		},
	}
	return cmd
}

func runHelp(w, errW io.Writer, root *cobra.Command, args []string) int {
	target, bad := resolveHelpTopic(root, args)
	if bad != "" {
		_, _ = fmt.Fprintf(errW, "barista: unknown help topic %q\n", strings.Join(args, " "))
		if len(target.Commands()) > 0 {
			_, _ = fmt.Fprintf(errW, "available topics under %s:\n", target.CommandPath())
			for _, c := range target.Commands() {
				if !c.Hidden {
					_, _ = fmt.Fprintf(errW, "  %s\n", c.Name())
				}
			}
		}
		return 2
	}
	printHelpTopic(w, target)
	return 0
}

func resolveHelpTopic(root *cobra.Command, args []string) (*cobra.Command, string) {
	cur := root
	for _, arg := range args {
		var next *cobra.Command
		for _, c := range cur.Commands() {
			if c.Name() == arg {
				next = c
				break
			}
			for _, a := range c.Aliases {
				if a == arg {
					next = c
					break
				}
			}
			if next != nil {
				break
			}
		}
		if next == nil {
			return cur, arg
		}
		cur = next
	}
	return cur, ""
}

func printHelpTopic(w io.Writer, c *cobra.Command) {
	_, _ = fmt.Fprintln(w, c.UseLine())
	short := c.Short
	if short == "" {
		short = c.Long
	}
	if short != "" {
		_, _ = fmt.Fprintf(w, "\n%s\n", short)
	}
	detail := doc.Detail(c)
	if detail == "" {
		detail = c.Long
	}
	if detail != "" && detail != short {
		_, _ = fmt.Fprintf(w, "\n%s\n", detail)
	}
	if c.Example != "" {
		_, _ = fmt.Fprintf(w, "\nExamples:\n%s\n", c.Example)
	}
	if flags := strings.TrimRight(c.LocalFlags().FlagUsages(), " \t\n"); flags != "" {
		_, _ = fmt.Fprintf(w, "\nFlags:\n%s\n", flags)
	}
	var subs []*cobra.Command
	for _, sub := range c.Commands() {
		if !sub.Hidden {
			subs = append(subs, sub)
		}
	}
	if len(subs) > 0 {
		_, _ = fmt.Fprintln(w, "\nCommands:")
		width := 0
		for _, sub := range subs {
			if len(sub.Name()) > width {
				width = len(sub.Name())
			}
		}
		for _, sub := range subs {
			_, _ = fmt.Fprintf(w, "  %-*s  %s\n", width, sub.Name(), sub.Short)
		}
	}
	if c.HasParent() {
		_, _ = fmt.Fprintf(w, "\nGlobal flags: --json, --parallel (see \"barista help\")\n")
	}
}
