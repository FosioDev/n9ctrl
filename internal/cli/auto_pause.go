package cli

import (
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

func newAutoPauseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auto-pause",
		Short: "Pause media when the headphones come off and resume when put back on",
	}
	for _, action := range []struct {
		name, help string
		args       []string
	}{
		{"on", "Start auto-pause now and at login", []string{"enable", "--now", wearUnit}},
		{"off", "Stop auto-pause and disable it at login", []string{"disable", "--now", wearUnit}},
		{"status", "Show whether auto-pause is running and enabled at login",
			[]string{"show", "--property=LoadState,ActiveState,UnitFileState", wearUnit}},
	} {
		cmd.AddCommand(&cobra.Command{
			Use: action.name, Short: action.help, Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				proc := exec.CommandContext(cmd.Context(), "systemctl", append([]string{"--user"}, action.args...)...)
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
