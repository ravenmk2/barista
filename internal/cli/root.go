package cli

import (
	"github.com/spf13/cobra"

	"barista/internal/cli/doc"

	depscli "barista/internal/cli/deps"
	doctorcli "barista/internal/cli/doctor"
	gitcli "barista/internal/cli/git"
	gradlecli "barista/internal/cli/gradle"
	initcli "barista/internal/cli/init"
	javacli "barista/internal/cli/java"
	jdkcli "barista/internal/cli/jdk"
	mavencli "barista/internal/cli/maven"
	mvncli "barista/internal/cli/mvn"
	nodecli "barista/internal/cli/node"
	npmcli "barista/internal/cli/npm"
	repocli "barista/internal/cli/repo"
	upgradecli "barista/internal/cli/upgrade"
	uvcli "barista/internal/cli/uv"
)

var ExitCode int

func NewRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "barista",
		Short: "Multi-repo workspace and dev environment manager (" + version + ")",
		Long: "barista manages a multi-repo workspace (.barista/) and the Java/Node.js toolchains used to\n" +
			"build it. Run \"barista help\" for the full contract, \"barista help <command>\" for a command's\n" +
			"reference.",
		Annotations: map[string]string{doc.DetailKey: "barista manages a multi-repo workspace and the Java/Node.js toolchains used to build it.\n" +
			"\n" +
			"Workspace: a directory containing .barista/ (repos.json manifest, properties.json,\n" +
			"config.json). Workspace commands work from any directory inside it. User-level\n" +
			"state lives in ~/.barista/ (toolchain registries jdk.json/maven.json/gradle.json/\n" +
			"node.json, config.json, managed toolchains under toolchains/). Config file formats\n" +
			"are self-describing: barista schema list / show / validate.\n" +
			"\n" +
			"Toolchains: jdk/maven/gradle/node commands manage a registry of named installations\n" +
			"(install, add, discover, remove, set-default). The executors java/mvn/gradle/node/\n" +
			"npm/npx then run the resolved tool in the current directory; arguments after \"--\"\n" +
			"are passed through verbatim and --dry-run prints the resolved environment and full\n" +
			"command line without executing.\n" +
			"\n" +
			"Batch git: barista git <op> runs clone/status/checkout/fetch/pull/push across the\n" +
			"manifest repositories; narrow the target set with --repo/--label and tune\n" +
			"concurrency with --parallel. barista deps shows the declared inter-repo build order.\n" +
			"\n" +
			"Output contract: human-readable text on stdout, diagnostics on stderr. With --json,\n" +
			"stdout carries an envelope {\"schemaVersion\":1,\"command\":...,\"results\":[...]} with\n" +
			"machine-readable error codes. Exit codes: 0 success, 1 some operation failed,\n" +
			"2 usage or configuration error (USAGE_ERROR for invalid arguments with --json). Non-TTY runs never prompt; pass the documented flags\n" +
			"(e.g. --yes) instead. All operations are idempotent.\n" +
			"\n" +
			"Help system: \"barista <command> --help\" prints a short human summary; \"barista help\n" +
			"<command>\" prints the full reference (behavior contract, error codes, output shape).\n" +
			"Agents should use the latter. Config schemas: barista schema list / show / validate.\n" +
			"\n" +
			"Quick start: barista init -> barista repo add <url> (or git clone) ->\n" +
			"barista jdk install temurin17 -> barista mvn -- clean install. Run barista doctor\n" +
			"to health-check the setup."},
	}
	root.PersistentFlags().Bool("json", false, "output results as JSON")
	root.PersistentFlags().Int("parallel", 10, "max concurrent repo operations")
	root.AddCommand(gitcli.NewCmd(&ExitCode))
	root.AddCommand(initcli.NewCmd(&ExitCode))
	root.AddCommand(jdkcli.NewCmd(&ExitCode))
	root.AddCommand(mavencli.NewCmd(&ExitCode))
	root.AddCommand(mvncli.NewCmd(&ExitCode))
	root.AddCommand(javacli.NewCmd(&ExitCode))
	root.AddCommand(gradlecli.NewCmd(&ExitCode))
	root.AddCommand(nodecli.NewCmd(&ExitCode))
	root.AddCommand(npmcli.NewNpmCmd(&ExitCode))
	root.AddCommand(npmcli.NewNpxCmd(&ExitCode))
	root.AddCommand(repocli.NewCmd(&ExitCode))
	root.AddCommand(depscli.NewCmd(&ExitCode))
	root.AddCommand(doctorcli.NewCmd(&ExitCode))
	root.AddCommand(upgradecli.NewCmd(&ExitCode, version))
	root.AddCommand(uvcli.NewCmd(&ExitCode))
	root.AddCommand(schemaCmd())
	root.AddCommand(helpCmd())
	return root
}
