package registry

import (
	"github.com/spf13/cobra"

	"barista/internal/configfile"
	"barista/internal/output"
)

func Writer(path func() (string, error), fail func(*cobra.Command, *output.ErrInfo)) func(*cobra.Command) *cobra.Command {
	return func(c *cobra.Command) *cobra.Command {
		run := c.RunE
		c.RunE = func(cmd *cobra.Command, args []string) error {
			p, err := path()
			if err == nil {
				var unlock func()
				unlock, err = configfile.Lock(p)
				if err == nil {
					defer unlock()
					return run(cmd, args)
				}
			}
			fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
			return nil
		}
		return c
	}
}
