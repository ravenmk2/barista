package mavencli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/cli/registry"
	"barista/internal/jdk"
	"barista/internal/maven"
	"barista/internal/output"
	"barista/internal/workspace"
)

var exitCode *int

func NewCmd(exit *int) *cobra.Command {
	exitCode = exit
	cmd := &cobra.Command{
		Use:   "maven",
		Short: "Manage registered Maven installations",
		Long:  "Manage the user-level Maven registry: install, register, resolve and configure Maven installations. No workspace required; workspace properties can override the default and JDK inside a workspace.",
		Annotations: map[string]string{doc.DetailKey: "Manage the user-level Maven registry at ~/.barista/maven.json (installations, default, jdk, installDir). No workspace is required; inside a workspace, .barista/properties.json can override the default (maven.default) and the JDK (jdk).\n" +
			"Read-only resolution (which / path / home): exact name, then exact version, then the numeric prefix is progressively widened (3.9.11 > 3.9.* > 3.*) picking the highest version. remove / uninstall / set-default take an exact registered name instead.\n" +
			"install downloads sha512-verified releases from the Apache archive into the managed install dir (default ~/.barista/toolchains/maven, changed with set-install-dir); discover and add register installations already on disk.\n" +
			"barista mvn runs Maven with the resolved installation, JDK, settings.xml and local repository.\n" +
			"Non-TTY runs never prompt; install and uninstall name the flag that pre-answers their question: --yes.\n" +
			"Text results go to stdout, diagnostics to stderr; --json switches stdout to the {\"schemaVersion\":1,\"command\":...,\"results\":[...]} envelope. Exit codes: 0 success, 1 an operation failed, 2 usage/config error."},
	}
	write := registry.Writer(maven.RegistryPath, fail)
	cmd.AddCommand(
		listCmd(),
		write(addCmd()),
		write(removeCmd()),
		write(setDefaultCmd()),
		write(setJdkCmd()),
		write(setInstallDirCmd()),
		whichCmd(),
		pathCmd(),
		homeCmd(),
		write(discoverCmd()),
		installCmd(),
		availableCmd(),
		write(uninstallCmd()),
		configCmd(),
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

func configErrInfo(err error) *output.ErrInfo {
	e := &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()}
	var le *workspace.LoadError
	if errors.As(err, &le) {
		e.Code, e.Message, e.Hint = le.Code, le.Message, le.Hint
	}
	return e
}

func loadRegistry(cmd *cobra.Command) (*maven.Registry, string, bool) {
	p, err := maven.RegistryPath()
	if err != nil {
		fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
		return nil, "", false
	}
	reg, e := maven.Load(p)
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

func saveRegistry(cmd *cobra.Command, reg *maven.Registry, path string) bool {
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

func workspaceProperties(cmd *cobra.Command) (workspace.Properties, bool) {
	root := findWorkspaceRoot()
	if root == "" {
		return nil, true
	}
	props, err := workspace.LoadProperties(filepath.Join(root, ".barista", "properties.json"))
	if err != nil {
		e := &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()}
		var le *workspace.LoadError
		if errors.As(err, &le) {
			e.Code, e.Message, e.Hint = le.Code, le.Message, le.Hint
		}
		fail(cmd, e)
		return nil, false
	}
	return props, true
}

func requireWorkspaceRoot(cmd *cobra.Command) (string, bool) {
	root := findWorkspaceRoot()
	if root == "" {
		fail(cmd, &output.ErrInfo{
			Code:    output.CodeWorkspaceNotFound,
			Message: "no .barista workspace found in current directory or any parent",
			Hint:    "run inside a barista workspace, or use --scope user",
		})
		return "", false
	}
	return root, true
}

func findWorkspaceRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return workspace.FindWorkspaceRoot(cwd)
}

func addScopeFlag(cmd *cobra.Command) {
	cmd.Flags().String("scope", "user", "where to write: user (~/.barista/maven.json) or workspace (<workspace>/.barista/properties.json)")
}

func scopeOf(cmd *cobra.Command) (string, bool) {
	s, _ := cmd.Flags().GetString("scope")
	if s != "user" && s != "workspace" {
		fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: fmt.Sprintf("invalid --scope %q (want user|workspace)", s)})
		return "", false
	}
	return s, true
}

func writeWorkspaceProperty(cmd *cobra.Command, key, value string) bool {
	root, ok := requireWorkspaceRoot(cmd)
	if !ok {
		return false
	}
	p := filepath.Join(root, ".barista", "properties.json")
	if err := workspace.SetProperty(p, key, value); err != nil {
		e := &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()}
		var le *workspace.LoadError
		if errors.As(err, &le) {
			e.Code, e.Message, e.Hint = le.Code, le.Message, le.Hint
		}
		fail(cmd, e)
		return false
	}
	return true
}

type effectiveSettings struct {
	Default, DefaultSource string
	Jdk, JdkSource         string
}

func effective(reg *maven.Registry, props workspace.Properties) effectiveSettings {
	var eff effectiveSettings
	if v, ok := props.String("maven.default"); ok && v != "" {
		eff.Default, eff.DefaultSource = v, "workspace"
	} else if reg.Default != "" {
		eff.Default, eff.DefaultSource = reg.Default, "user"
	}
	if v, ok := props.String("jdk"); ok && v != "" {
		eff.Jdk, eff.JdkSource = v, "workspace"
	} else if reg.Jdk != "" {
		eff.Jdk, eff.JdkSource = reg.Jdk, "user"
	}
	return eff
}

func resolveEffectiveDefault(reg *maven.Registry, eff effectiveSettings) (*maven.Entry, string, *output.ErrInfo) {
	if eff.Default == "" {
		return nil, "", &output.ErrInfo{
			Code:    output.CodeMavenNotFound,
			Message: "no default maven configured",
			Hint:    "set one with: barista maven set-default <name>",
		}
	}
	if e := reg.Find(eff.Default); e != nil {
		return e, "default:" + eff.DefaultSource, nil
	}
	return nil, "", &output.ErrInfo{
		Code:    output.CodeMavenNotFound,
		Message: fmt.Sprintf("default maven %q (from %s config) is not registered", eff.Default, eff.DefaultSource),
		Hint:    "run: barista maven list; fix with: barista maven set-default <name> --scope " + eff.DefaultSource,
	}
}

func resolveJdkSpec(cmd *cobra.Command, spec string) (*jdk.Entry, *output.ErrInfo) {
	p, err := jdk.RegistryPath()
	if err != nil {
		return nil, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()}
	}
	reg, e := jdk.Load(p)
	if e != nil {
		return nil, e
	}
	entry, _, re := reg.Resolve(spec)
	if re != nil {
		return nil, re
	}
	return entry, nil
}

func autoName(reg *maven.Registry, version string) string {
	return reg.AvailableName(maven.NameFor(version))
}

func customNameError(name string) *output.ErrInfo {
	if !maven.ValidName(name) {
		return &output.ErrInfo{
			Code:    output.CodeConfigError,
			Message: fmt.Sprintf("invalid maven name %q (want [a-z0-9][a-z0-9._-]*)", name),
		}
	}
	if maven.LooksLikeVersion(name) {
		return &output.ErrInfo{
			Code:    output.CodeConfigError,
			Message: fmt.Sprintf("maven name %q must not look like a version (ambiguous in barista maven which)", name),
		}
	}
	return nil
}
