package main

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"

	"barista/internal/cli"
	"barista/internal/output"
)

var version = "dev"

func main() {
	root := cli.NewRootCmd(version)
	if err := fang.Execute(context.Background(), root, fang.WithVersion(version)); err != nil {
		if command, ok := jsonUsage(root, os.Args[1:]); ok {
			_ = output.WriteJSON(os.Stdout, output.ErrorEnvelope(command, &output.ErrInfo{Code: output.CodeUsageError, Message: err.Error()}))
		}
		os.Exit(2)
	}
	os.Exit(cli.ExitCode)
}

func jsonUsage(root *cobra.Command, args []string) (string, bool) {
	cmd, _, err := root.Find(args)
	if err != nil || cmd == nil {
		cmd = root
	}
	name := strings.TrimPrefix(cmd.CommandPath(), root.Name()+" ")
	if name == "help" || name == "schema" || strings.HasPrefix(name, "schema ") {
		return name, false
	}
	enabled := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "--") {
			continue
		}
		key, value, hasValue := strings.Cut(arg[2:], "=")
		if key == "json" {
			enabled = true
			if hasValue {
				enabled, _ = strconv.ParseBool(value)
			}
			continue
		}
		if f := cmd.Flag(key); !hasValue && f != nil && f.NoOptDefVal == "" {
			i++
		}
	}
	return name, enabled
}
