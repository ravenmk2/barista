package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/gradle"
	"barista/internal/jdk"
	"barista/internal/maven"
	"barista/internal/node"
	"barista/internal/workspace"
	"barista/schemas"
)

func schemaCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schema",
		Short: "Inspect embedded JSON Schemas for barista config files",
		Long:  "Inspect the JSON Schemas embedded in the binary for every barista config file. Works anywhere; validate needs a workspace only when no file argument is given.",
		Annotations: map[string]string{doc.DetailKey: "schema exposes the JSON Schemas embedded in the binary for every barista config file: repos\n" +
			"(workspace manifest), properties (workspace preferences), config (user and workspace settings),\n" +
			"jdk/maven/gradle/node (user-level registries) and release (barista's own upgrade manifest).\n" +
			"Bare \"barista schema\" prints the same list as \"barista schema list\". list and show work anywhere;\n" +
			"validate checks a given file or each schema's default location, so workspace-level schemas need a\n" +
			"workspace when no file argument is given."},
		Example: `  barista schema list
  barista schema show repos
  barista schema validate config`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			printSchemaList(os.Stdout)
			return nil
		},
	}
	cmd.AddCommand(schemaListCmd(), schemaShowCmd(), schemaValidateCmd())
	return cmd
}

func printSchemaList(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Available schemas:")
	for _, e := range schemas.List() {
		_, _ = fmt.Fprintf(w, "  %-10s %s\n", e.Name, e.Description)
	}
}

func schemaListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available schemas",
		Long:  "Print each schema name and the config file it describes; the same output as bare \"barista schema\".",
		Annotations: map[string]string{doc.DetailKey: "Print each schema name and the config file it describes; the same output as bare \"barista schema\".\n" +
			"The names are the <name> arguments of show and validate."},
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			printSchemaList(os.Stdout)
			return nil
		},
	}
}

func schemaShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "show <name>",
		ValidArgsFunction: comp.Fn(comp.SchemaNames),
		Short:             "Print a schema as JSON",
		Long:              "Print the raw JSON Schema document for <name> to stdout — pipe it into a file or feed it to an editor integration.",
		Annotations: map[string]string{doc.DetailKey: "Print the raw JSON Schema document for <name> to stdout — pipe it into a file or feed it to an\n" +
			"editor integration. Names: barista schema list.\n" +
			"An unknown name prints the available schemas to stderr and exits 2."},
		Example: `  barista schema show repos > repos.schema.json
  barista schema show config`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			e, err := schemas.Get(args[0])
			if err != nil {
				schemaUsageError(err)
				return nil
			}
			_, err = os.Stdout.Write(e.Raw)
			return err
		},
	}
}

type validateResult struct {
	Schema string          `json:"schema"`
	File   *string         `json:"file"`
	Valid  bool            `json:"valid"`
	Errors []schemas.Issue `json:"errors"`
}

type scopeResult struct {
	Scope  string          `json:"scope"`
	File   *string         `json:"file"`
	Valid  bool            `json:"valid"`
	Errors []schemas.Issue `json:"errors"`
}

type scopedValidateResult struct {
	Schema  string        `json:"schema"`
	Results []scopeResult `json:"results"`
}

func schemaValidateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate <name> [file]",
		Short: "Validate a config file against an embedded schema",
		Long:  "Validate a file (or a schema's default location) against an embedded schema and print the verdict as JSON on stdout, regardless of --json.",
		Annotations: map[string]string{doc.DetailKey: "Validate a file (or a schema's default location) and print the verdict as JSON on stdout:\n" +
			"{\"schema\",\"file\",\"valid\",\"errors\":[{\"path\",\"message\"}]}. Output is JSON regardless of --json.\n" +
			"Exit 0 when valid, 1 when schema violations are found, 2 on usage or read errors (unknown schema,\n" +
			"bad --scope, unreadable file, or a missing workspace for workspace-level defaults).\n" +
			"Without a file, the defaults are the user registries for jdk/maven/gradle/node and\n" +
			"<workspace>/.barista/<name>.json for every other schema.\n" +
			"Schema \"config\" without a file validates BOTH levels — user (~/.barista/config.json) and workspace\n" +
			"(.barista/config.json); a missing file at a level counts as valid. --scope user|workspace restricts\n" +
			"config to one level and cannot be combined with a file argument."},
		Example: `  barista schema validate repos
  barista schema validate config --scope workspace
  barista schema validate jdk ~/.barista/jdk.json`,
		Args: cobra.RangeArgs(1, 2),
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return comp.SchemaNames(), cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveDefault
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if _, err := schemas.Get(name); err != nil {
				schemaUsageError(err)
				return nil
			}
			scope, _ := cmd.Flags().GetString("scope")
			if scope != "" && scope != "user" && scope != "workspace" {
				schemaEnvError(fmt.Sprintf("invalid --scope %q (want user|workspace)", scope))
				return nil
			}
			if scope != "" && name != "config" {
				schemaEnvError("--scope only applies to schema \"config\"")
				return nil
			}
			if len(args) == 2 {
				if scope != "" {
					schemaEnvError("--scope cannot be used with an explicit file")
					return nil
				}
				b, err := os.ReadFile(args[1])
				if err != nil {
					schemaEnvError(fmt.Sprintf("cannot read %s: %v", args[1], err))
					return nil
				}
				var filePath *string
				if abs, err := filepath.Abs(args[1]); err == nil {
					p := filepath.ToSlash(abs)
					filePath = &p
				}
				issues, envErr := validateData(name, b)
				if envErr != "" {
					schemaEnvError(envErr)
					return nil
				}
				writeValidateResult(validateResult{Schema: name, File: filePath, Valid: len(issues) == 0, Errors: issues})
				if len(issues) > 0 {
					ExitCode = 1
				}
				return nil
			}
			if name == "config" {
				validateConfigScopes(scope)
				return nil
			}
			var p string
			switch name {
			case "jdk":
				var err error
				p, err = jdk.RegistryPath()
				if err != nil {
					schemaEnvError(err.Error())
					return nil
				}
			case "maven":
				var err error
				p, err = maven.RegistryPath()
				if err != nil {
					schemaEnvError(err.Error())
					return nil
				}
			case "gradle":
				var err error
				p, err = gradle.RegistryPath()
				if err != nil {
					schemaEnvError(err.Error())
					return nil
				}
			case "node":
				var err error
				p, err = node.RegistryPath()
				if err != nil {
					schemaEnvError(err.Error())
					return nil
				}
			default:
				cwd, _ := os.Getwd()
				root, err := workspace.FindRoot(cwd)
				if err != nil {
					schemaEnvError(err.Error())
					return nil
				}
				p = filepath.Join(root, ".barista", name+".json")
			}
			b, err := os.ReadFile(p)
			if err != nil {
				schemaEnvError(fmt.Sprintf("cannot read %s: %v", filepath.ToSlash(p), err))
				return nil
			}
			issues, envErr := validateData(name, b)
			if envErr != "" {
				schemaEnvError(envErr)
				return nil
			}
			sp := filepath.ToSlash(p)
			writeValidateResult(validateResult{Schema: name, File: &sp, Valid: len(issues) == 0, Errors: issues})
			if len(issues) > 0 {
				ExitCode = 1
			}
			return nil
		},
	}
	cmd.Flags().String("scope", "", "for config: validate only this level (user|workspace)")
	return cmd
}

func validateData(name string, data []byte) (issues []schemas.Issue, envErr string) {
	issues, err := schemas.Validate(name, data)
	if err != nil {
		return nil, err.Error()
	}
	if issues == nil {
		issues = []schemas.Issue{}
	}
	return issues, ""
}

func validateConfigScopes(scope string) {
	var results []scopeResult
	fail := false
	if scope == "" || scope == "user" {
		up, err := workspace.UserConfigPath()
		if err != nil {
			schemaEnvError(err.Error())
			return
		}
		r, envErr := validateScopeFile("user", up)
		if envErr != "" {
			schemaEnvError(envErr)
			return
		}
		results = append(results, r)
	}
	if scope == "" || scope == "workspace" {
		cwd, _ := os.Getwd()
		root, err := workspace.FindRoot(cwd)
		if err != nil {
			schemaEnvError(err.Error())
			return
		}
		r, envErr := validateScopeFile("workspace", filepath.Join(root, ".barista", "config.json"))
		if envErr != "" {
			schemaEnvError(envErr)
			return
		}
		results = append(results, r)
	}
	for _, r := range results {
		if !r.Valid {
			fail = true
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(scopedValidateResult{Schema: "config", Results: results})
	if fail {
		ExitCode = 1
	}
}

func validateScopeFile(scope, path string) (scopeResult, string) {
	r := scopeResult{Scope: scope, Errors: []schemas.Issue{}, Valid: true}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return r, ""
		}
		return r, fmt.Sprintf("cannot read %s: %v", filepath.ToSlash(path), err)
	}
	sp := filepath.ToSlash(path)
	r.File = &sp
	issues, envErr := validateData("config", data)
	if envErr != "" {
		return r, envErr
	}
	r.Errors = issues
	r.Valid = len(issues) == 0
	return r, ""
}

func writeValidateResult(r validateResult) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(r)
}

func schemaUsageError(err error) {
	fmt.Fprintf(os.Stderr, "barista: %v\n", err)
	fmt.Fprintln(os.Stderr, "available schemas:")
	for _, e := range schemas.List() {
		fmt.Fprintf(os.Stderr, "  %s\n", e.Name)
	}
	ExitCode = 2
}

func schemaEnvError(msg string) {
	fmt.Fprintf(os.Stderr, "barista: %s\n", msg)
	ExitCode = 2
}
