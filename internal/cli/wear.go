package cli

import (
	"time"

	"github.com/fosiodev/n9ctrl/internal/core"
	"github.com/spf13/cobra"
)

func newWearListenerCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "listen-wear",
		Hidden: true,
		Short:  "Listen for USB wear events for the desktop media service",
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			dev := core.NewWithOptions(nil, newLogger(verboseFlag(cmd)), core.Options{Passive: true})
			defer dev.Close()
			tick := time.NewTicker(2 * time.Second)
			defer tick.Stop()
			for {
				// Open is idempotent and a missing dongle can be plugged in later.
				dev.Open(ctx)
				select {
				case <-ctx.Done():
					return nil
				case <-tick.C:
				}
			}
		},
	}
}
