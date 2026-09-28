package doc

import "github.com/spf13/cobra"

// DetailKey annotates a command with its full reference text, printed by
// "barista help <command>". Long stays the short human summary for --help.
const DetailKey = "barista/detail"

func Detail(c *cobra.Command) string {
	return c.Annotations[DetailKey]
}
