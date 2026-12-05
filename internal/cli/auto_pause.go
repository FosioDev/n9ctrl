package cli

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/spf13/cobra"
)

//go:embed desktop/wear_media.py
var wearMediaScript string

const wearUnit = "n9ctrl-wear.service"

func wearSystemctl(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...)
}

func wearSwitchArgs(on bool) []string {
	action := "disable"
	if on {
		action = "enable"
	}
	return []string{action, "--now", wearUnit}
}

const wearProperties = "--property=LoadState,ActiveState,UnitFileState"

func newAutoPauseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auto-pause",
		Short: "Pause media when the headphones come off and resume when put back on",
	}
	for _, action := range []struct {
		name, help string
		args       []string
	}{
		{"on", "Start auto-pause now and at login", wearSwitchArgs(true)},
		{"off", "Stop auto-pause and disable it at login", wearSwitchArgs(false)},
		{"status", "Show whether auto-pause is running and enabled at login",
			[]string{"show", wearProperties, wearUnit}},
	} {
		cmd.AddCommand(&cobra.Command{
			Use: action.name, Short: action.help, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				proc := wearSystemctl(cmd.Context(), action.args...)
				proc.Stdout, proc.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
				return proc.Run()
			},
		})
	}
	cmd.AddCommand(&cobra.Command{
		Use: "run", Short: "Run the MPRIS listener in the foreground", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			python, err := exec.LookPath("python3")
			if err != nil {
				return fmt.Errorf("auto-pause requires Python 3 and dbus-python: %w", err)
			}
			binary, err := os.Executable()
			if err != nil {
				return err
			}
			return syscall.Exec(python, []string{python, "-c", wearMediaScript, binary}, os.Environ())
		},
	})
	return cmd
}
