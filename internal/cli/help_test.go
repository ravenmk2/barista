package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
)

func walkCommands(root *cobra.Command, fn func(*cobra.Command)) {
	fn(root)
	for _, c := range root.Commands() {
		walkCommands(c, fn)
	}
}

func TestEveryCommandHasDetail(t *testing.T) {
	root := NewRootCmd("test")
	walkCommands(root, func(c *cobra.Command) {
		if strings.TrimSpace(doc.Detail(c)) == "" {
			t.Errorf("%s: missing %q annotation (full reference for \"barista help\")", c.CommandPath(), doc.DetailKey)
		}
	})
}

func TestLongStaysSingleParagraph(t *testing.T) {
	root := NewRootCmd("test")
	walkCommands(root, func(c *cobra.Command) {
		if strings.TrimSpace(c.Long) == "" {
			t.Errorf("%s: Long is empty (want a 1-2 sentence human summary)", c.CommandPath())
		}
		if strings.Contains(c.Long, "\n\n") {
			t.Errorf("%s: Long has multiple paragraphs; move the detail into the %q annotation", c.CommandPath(), doc.DetailKey)
		}
	})
}

func TestHelpCommandTopic(t *testing.T) {
	root := NewRootCmd("test")
	var out, errOut bytes.Buffer
	if code := runHelp(&out, &errOut, root, []string{"jdk", "install"}); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errOut.String())
	}
	s := out.String()
	for _, want := range []string{"barista jdk install <distro><major>", "temurin17", "--attempts", "--mirror"} {
		if !strings.Contains(s, want) {
			t.Errorf("help jdk install output missing %q\n%s", want, s)
		}
	}
}

func TestHelpCommandRoot(t *testing.T) {
	root := NewRootCmd("test")
	var out, errOut bytes.Buffer
	if code := runHelp(&out, &errOut, root, nil); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errOut.String())
	}
	s := out.String()
	for _, want := range []string{"Output contract", "Commands:", "jdk", "help"} {
		if !strings.Contains(s, want) {
			t.Errorf("bare help output missing %q", want)
		}
	}
}

func TestHelpCommandGroup(t *testing.T) {
	root := NewRootCmd("test")
	var out, errOut bytes.Buffer
	if code := runHelp(&out, &errOut, root, []string{"jdk"}); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, errOut.String())
	}
	s := out.String()
	if !strings.Contains(s, "Commands:") || !strings.Contains(s, "install") {
		t.Errorf("help jdk should list subcommands\n%s", s)
	}
}

func TestHelpCommandUnknownTopic(t *testing.T) {
	root := NewRootCmd("test")
	var out, errOut bytes.Buffer
	if code := runHelp(&out, &errOut, root, []string{"jdk", "bogus"}); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "unknown help topic") {
		t.Errorf("stderr should name the unknown topic\n%s", errOut.String())
	}
	if !strings.Contains(errOut.String(), "install") {
		t.Errorf("stderr should list jdk sub-topics\n%s", errOut.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout should stay empty on unknown topic\n%s", out.String())
	}
}
