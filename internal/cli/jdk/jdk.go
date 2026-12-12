package jdkcli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/cli/registry"
	"barista/internal/jdk"
	"barista/internal/output"
	"barista/internal/workspace"
)

var exitCode *int

func NewCmd(exit *int) *cobra.Command {
	exitCode = exit
	cmd := &cobra.Command{
		Use:   "jdk",
		Short: "Manage registered JDK installations",
		Long:  "Manage the user-level JDK registry at ~/.barista/jdk.json. No workspace is required; only \"use\" needs one.",
		Annotations: map[string]string{doc.DetailKey: "Manage the user-level JDK registry at ~/.barista/jdk.json. No workspace is required; only \"use\" needs one.\n" +
			"Each JDK has a unique name and a major version. Barista-installed JDKs are named <distro><major> (e.g. temurin17) and marked managed; \"jdk add\" and \"jdk discover\" register existing installations under names they choose.\n" +
			"Resolution: a numeric argument (e.g. 17) picks the default registered for that major (set via \"jdk set-default\"), else the highest version of that major; any other argument is an exact name lookup.\n" +
			"Installable distros: corretto, graalvm, microsoft, temurin, zulu (list releases: barista jdk available). Managed installs land in the managed install dir (default ~/.barista/toolchains/jdk; change it with \"jdk set-install-dir\").\n" +
			"Temurin downloads can go through a download mirror (config download.mirror / jdk.download.mirror, or --mirror on install/download) with one automatic fallback to the official source; presets: cn, tuna, huawei, tencent; official disables mirroring.\n" +
			"Exit codes: 0 success, 1 an operation failed, 2 usage or config error. Non-TTY runs never prompt (uninstall requires --yes)."},
	}
	write := registry.Writer(jdk.RegistryPath, fail)
	cmd.AddCommand(
		listCmd(),
		write(addCmd()),
		write(removeCmd()),
		write(setDefaultCmd()),
		write(setInstallDirCmd()),
		useCmd(),
		whichCmd(),
		pathCmd(),
		homeCmd(),
		envCmd(),
		write(discoverCmd()),
		installCmd(),
		downloadCmd(),
		availableCmd(),
		write(uninstallCmd()),
	)
	return cmd
}

func commandName(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath(), "barista ")
}

func fail(cmd *cobra.Command, e *output.ErrInfo) {
	fmt.Fprintf(os.Stderr, "barista: %s: %s\n", e.Code, e.Message)
	if e.Hint != "" {
		fmt.Fprintf(os.Stderr, "hint: %s\n", e.Hint)
	}
	if jsonOut, _ := cmd.Flags().GetBool("json"); jsonOut {
		_ = output.WriteJSON(os.Stdout, output.ErrorEnvelope(commandName(cmd), e))
	}
	*exitCode = 2
}

func loadRegistry(cmd *cobra.Command) (*jdk.Registry, string, bool) {
	p, err := jdk.RegistryPath()
	if err != nil {
		fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
		return nil, "", false
	}
	reg, e := jdk.Load(p)
	if e != nil {
		fail(cmd, e)
		return nil, "", false
	}
	return reg, p, true
}

func userSettings(cmd *cobra.Command) (workspace.ConfigFile, output.Palette, bool) {
	cfg, err := workspace.LoadUserConfig()
	if err != nil {
		e := &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()}
		var le *workspace.LoadError
		if errors.As(err, &le) {
			e.Code, e.Message, e.Hint = le.Code, le.Message, le.Hint
		}
		fail(cmd, e)
		return workspace.ConfigFile{}, output.NewPalette(false), false
	}
	return cfg, output.NewPalette(output.ColorEnabled(cfg.Color), cfg.ColorProfile), true
}

func saveRegistry(cmd *cobra.Command, reg *jdk.Registry, path string) bool {
	if e := reg.Save(path); e != nil {
		fail(cmd, e)
		return false
	}
	return true
}

func finish(cmd *cobra.Command, results []output.Result) {
	if jsonOut, _ := cmd.Flags().GetBool("json"); jsonOut {
		_ = output.WriteJSON(os.Stdout, output.NewEnvelope(commandName(cmd), "", results))
	}
	*exitCode = output.ExitCode(results)
}

func failResult(cmd *cobra.Command, p output.Palette, res output.Result) {
	if jsonOut, _ := cmd.Flags().GetBool("json"); !jsonOut {
		_, _ = fmt.Fprintln(os.Stderr, p.Red(fmt.Sprintf("failed %s: %s: %s", res.Name, res.Error.Code, res.Error.Message)))
		if res.Error.Hint != "" {
			_, _ = fmt.Fprintln(os.Stderr, p.Dim("hint: "+res.Error.Hint))
		}
	}
	finish(cmd, []output.Result{res})
}
