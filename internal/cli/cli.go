package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/fosiodev/n9ctrl/internal/core"
	"github.com/spf13/cobra"
)

const commandName = "n9ctrl"

// Run executes the CLI with the given arguments.
func Run(ctx context.Context, args []string) error {
	root := newRootCmd()
	root.SetArgs(args)
	root.SetContext(ctx)
	return root.Execute()
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   commandName,
		Short: "Control the AKG N9 Hybrid through its USB dongle",
		Long: `Control the AKG N9 Hybrid headphones through the 2.4 GHz USB dongle.

Run without a subcommand to open the full-screen TUI. Use one of the commands
below for non-interactive CLI operations.`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runTUI(cmd)
		},
	}

	root.PersistentFlags().BoolP("verbose", "v", false, "verbose logs")

	root.AddCommand(
		newStatusCmd(),
		newBatteryCmd(),
		newWearListenerCmd(),
		newAutoPauseCmd(),
		newModeCmd(),
		newSourceCmd(),
		newGetCmd(),
		newSetCmd(),
		newExportCmd(),
		newImportCmd(),
	)

	return root
}

func verboseFlag(cmd *cobra.Command) bool {
	v, _ := cmd.Flags().GetBool("verbose")
	return v
}

func withState(cmd *cobra.Command, fn func(*core.N9, core.State) error) error {
	dev, st, err := connectAndLoad(cmd.Context(), verboseFlag(cmd))
	if err != nil {
		return err
	}
	defer dev.Close()
	return fn(dev, st)
}

func withClient(cmd *cobra.Command, fn func(*core.N9) error) error {
	dev, err := connect(cmd.Context(), verboseFlag(cmd))
	if err != nil {
		return err
	}
	defer dev.Close()
	return fn(dev)
}

func newLogger(verbose bool) *slog.Logger {
	lvl := slog.LevelWarn
	if verbose {
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: lvl,
	}))
}

// connect opens a one-shot controller. It only opens the dongle; no full
// resource snapshot is loaded, so callers decide what to read or write.
func connect(ctx context.Context, verbose bool) (*core.N9, error) {
	dev := core.NewWithOptions(nil, newLogger(verbose), core.Options{Watch: false})
	if err := dev.Open(ctx); err != nil {
		dev.Close()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("USB dongle not found (check connection and udev rules)")
		}
		return nil, fmt.Errorf("open dongle: %w", err)
	}
	return dev, nil
}

func resourceError(err error) error {
	switch {
	case errors.Is(err, core.ErrNoDongle):
		return errors.New("USB dongle not found (check connection and udev rules)")
	case errors.Is(err, core.ErrNoResponse):
		return errors.New("dongle connected, but headset did not respond (is it turned on?)")
	default:
		return err
	}
}

func connectAndLoad(ctx context.Context, verbose bool) (*core.N9, core.State, error) {
	logger := newLogger(verbose)

	stateCh := make(chan core.State, 32)
	dev := core.New(func(s core.State) {
		select {
		case stateCh <- s:
		default:
		}
	}, logger)

	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()

	for {
		select {
		case s := <-stateCh:
			if s.Battery != nil && s.RecLoaded {
				return dev, s, nil
			}
		case <-timeout.C:
			st := dev.State()
			if st.Battery != nil || len(st.Rec) > 0 {
				return dev, st, nil
			}
			dev.Close()
			if !st.Dongle {
				return nil, core.State{}, errors.New("USB dongle not found (check connection and udev rules)")
			}
			return nil, core.State{}, errors.New("dongle connected, but headset did not respond (is it turned on?)")
		case <-ctx.Done():
			dev.Close()
			return nil, core.State{}, ctx.Err()
		}
	}
}

func newStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show device status and all current settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(cmd, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	return cmd
}

func runStatus(cmd *cobra.Command, asJSON bool) error {
	return withState(cmd, func(_ *core.N9, st core.State) error {
		if asJSON {
			return printStateJSON(st)
		}
		printState(st)
		return nil
	})
}

type statusOutput struct {
	Device    string         `json:"device"`
	Dongle    bool           `json:"dongle"`
	Headset   bool           `json:"headset"`
	Battery   *int           `json:"battery"`
	Mode      *string        `json:"mode"`
	Updated   *string        `json:"updated,omitempty"`
	Settings  map[string]any `json:"settings"`
	RecLoaded bool           `json:"rec_loaded"`
}

func printStateJSON(st core.State) error {
	out := statusOutput{
		Device:    deviceName,
		Dongle:    st.Dongle,
		Headset:   st.Headset,
		Battery:   st.Battery,
		Mode:      st.Mode,
		Updated:   st.Updated,
		Settings:  st.Rec,
		RecLoaded: st.RecLoaded,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = os.Stdout.Write(data)
	return err
}

func newBatteryCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "battery",
		Short: "Show the battery charge in percent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withClient(cmd, func(dev *core.N9) error {
				v, err := dev.ReadResource("battery")
				if err != nil {
					return resourceError(err)
				}
				battery, _ := numericValue(v)
				fmt.Printf("%d%%\n", battery)
				return nil
			})
		},
	}
}

func newModeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "mode [anc|ambient|off]",
		Short:             "Show or change the noise-control mode",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeMode,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return withClient(cmd, func(dev *core.N9) error {
					v, err := dev.ReadResource("mode")
					if err != nil {
						return resourceError(err)
					}
					fmt.Println(v)
					return nil
				})
			}

			mode := strings.ToLower(strings.TrimSpace(args[0]))
			if _, ok := core.Modes[mode]; !ok {
				return fmt.Errorf("invalid mode %q (want anc, ambient or off)", args[0])
			}
			return withClient(cmd, func(dev *core.N9) error {
				return applyMode(dev, mode)
			})
		},
	}
}

func applyMode(dev *core.N9, mode string) error {
	ok, err := dev.SetMode(mode)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("headset did not confirm mode change to %s", mode)
	}
	fmt.Printf("mode = %s\n", mode)
	return nil
}

func newSourceCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "source [bt|dongle|aux]",
		Short:             "Show or change the active audio source",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeSource,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return withClient(cmd, func(dev *core.N9) error {
					v, err := dev.ReadResource("source")
					if err != nil {
						return resourceError(err)
					}
					source, ok := numericValue(v)
					if !ok {
						return fmt.Errorf("unexpected source value %v", v)
					}
					fmt.Println(formatSource(source))
					return nil
				})
			}

			src, err := parseSource(args[0])
			if err != nil {
				return err
			}
			return withClient(cmd, func(dev *core.N9) error {
				return applyResource(dev, "source", src)
			})
		},
	}
}

func newGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "get <key>",
		Short:             "Read a single setting by key",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeGetKeys,
		RunE: func(cmd *cobra.Command, args []string) error {
			key := strings.ToLower(strings.TrimSpace(args[0]))
			if _, ok := knownSetting(key); !ok {
				return fmt.Errorf("unknown setting %q", args[0])
			}

			return withClient(cmd, func(dev *core.N9) error {
				v, err := dev.ReadResource(key)
				if err != nil {
					return resourceError(err)
				}
				out, ok := formatSettingValue(key, v)
				if !ok {
					return fmt.Errorf("setting %q has unsupported value %v", key, v)
				}
				fmt.Println(out)
				return nil
			})
		},
	}
}

func newSetCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:               "set <key> <value...>",
		Short:             "Change a setting",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completeSetArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			key := strings.ToLower(strings.TrimSpace(args[0]))
			want, err := parseSetting(key, args[1:])
			if err != nil {
				return err
			}

			return withClient(cmd, func(dev *core.N9) error {
				if key == "hires" {
					if cur, err := dev.ReadResource(key); err == nil && valEqual(cur, want) {
						fmt.Printf("hires is already %s\n", onOffValue(mustInt(want)))
						return nil
					}
					if !yes {
						ok, err := confirm(cmd, "Changing Hi-Res audio reboots the headset. Continue?")
						if err != nil {
							return err
						}
						if !ok {
							fmt.Println("aborted")
							return nil
						}
					}
				}

				if key == "mode" {
					mode, _ := want.(string)
					return applyMode(dev, mode)
				}

				if key == "anc_level" || key == "amb_level" {
					wantMode := "anc"
					if key == "amb_level" {
						wantMode = "ambient"
					}
					v, err := dev.ReadResource("mode")
					if err != nil {
						return resourceError(err)
					}
					curMode, _ := v.(string)
					if curMode != wantMode {
						return fmt.Errorf("%s can only be set when mode is %s (current mode: %s)", key, wantMode, curMode)
					}
				}

				return applyResource(dev, key, want)
			})
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation (for hires)")
	return cmd
}

func applyResource(dev *core.N9, key string, value any) error {
	ok, err := dev.SetResource(key, value)
	if err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	if !ok {
		return fmt.Errorf("headset did not confirm setting %s", key)
	}

	current := dev.State()
	if key == "source" {
		if v, ok := current.Rec[key]; ok {
			if n, ok := numericValue(v); ok {
				fmt.Printf("%s = %s\n", key, formatSource(n))
			}
		}
		return nil
	}

	if key == "hires" {
		if out, ok := formatSettingValue(key, value); ok {
			fmt.Printf("%s = %s\n", key, out)
		}
		fmt.Fprintln(os.Stderr, "Hi-Res audio changed; the headset will restart")
		return nil
	}

	if v, ok := current.Rec[key]; ok {
		if out, ok := formatSettingValue(key, v); ok {
			fmt.Printf("%s = %s\n", key, out)
			return nil
		}
	}
	if out, ok := formatSettingValue(key, value); ok {
		fmt.Printf("%s = %s\n", key, out)
	}
	return nil
}

func mustInt(v any) int {
	n, _ := numericValue(v)
	return n
}

func confirm(cmd *cobra.Command, prompt string) (bool, error) {
	fmt.Fprintf(cmd.ErrOrStderr(), "%s [y/N]: ", prompt)

	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}

const deviceName = "AKG N9 Hybrid"

func printState(s core.State) {
	rec := s.Rec
	seen := make(map[string]bool)
	mark := func(keys ...string) {
		for _, k := range keys {
			seen[k] = true
		}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	row := func(label, key, val string) {
		if key != "" {
			seen[key] = true
			fmt.Fprintf(w, "  %s\t[%s]\t%s\n", label, key, val)
		} else {
			fmt.Fprintf(w, "  %s\t\t%s\n", label, val)
		}
	}

	fmt.Fprintln(w, deviceName)
	fmt.Fprintln(w, strings.Repeat("─", 48))

	bat := "n/a"
	if s.Battery != nil {
		bat = fmt.Sprintf("%d%%", *s.Battery)
	}
	mode := "n/a"
	if s.Mode != nil {
		mode = *s.Mode
	}
	row("Battery", "", bat)
	row("Noise Mode", "", mode)
	row("Active Source", "source", valueStr(rec, "source"))

	fmt.Fprintln(w, "\n[Noise Control]")
	row("ANC Level", "anc_level", valueStr(rec, "anc_level"))
	row("Ambient Level", "amb_level", valueStr(rec, "amb_level"))
	row("Adaptive ANC", "anc_adapt", onOffStr(rec, "anc_adapt"))
	row("Auto Compensation", "auto_comp", onOffStr(rec, "auto_comp"))
	row("L/R Balance", "balance", valueStr(rec, "balance"))

	fmt.Fprintln(w, "\n[Audio & Sound]")
	row("Spatial Audio", "audio3d", valueStr(rec, "audio3d"))
	row("Low-volume dynamic EQ", "eq_bass", onOffStr(rec, "eq_bass"))
	row("Hi-Res Audio", "hires", onOffStr(rec, "hires"))
	row("Safe Sound", "safesound", onOffStr(rec, "safesound"))
	row("Volume Limiter", "limiter", onOffStr(rec, "limiter"))
	row("Audio Mode", "audio_mode", valueStr(rec, "audio_mode"))
	row("Sound Effect", "sound_effect", valueStr(rec, "sound_effect"))

	fmt.Fprintln(w, "\n[Microphone & Calls]")
	row("Mic Gain", "mic_gain", valueStr(rec, "mic_gain"))
	row("Mic Effect", "mic_effect", valueStr(rec, "mic_effect"))
	row("Chat Optimization", "chat_opt", onOffStr(rec, "chat_opt"))
	row("Smart Talk", "smart_talk", valueStr(rec, "smart_talk"))

	fmt.Fprintln(w, "\n[System]")
	row("Voice Prompts", "voice_prompt", onOffStr(rec, "voice_prompt"))
	row("Auto Power Off", "auto_off", valueStr(rec, "auto_off"))
	mark("auto_off")

	var extra []string
	for k := range rec {
		if !seen[k] {
			extra = append(extra, k)
		}
	}
	if len(extra) > 0 {
		slices.Sort(extra)
		fmt.Fprintln(w, "\n[Other]")
		for _, k := range extra {
			row(k, k, valueStr(rec, k))
		}
	}

	_ = w.Flush()
}

func valueStr(rec map[string]any, key string) string {
	v, ok := rec[key]
	if !ok {
		return "—"
	}
	if out, ok := formatSettingValue(key, v); ok {
		return out
	}
	return fmt.Sprintf("%v", v)
}

func onOffStr(rec map[string]any, key string) string {
	v, ok := rec[key]
	if !ok {
		return "—"
	}
	n, ok := numericValue(v)
	if !ok {
		return fmt.Sprintf("%v", v)
	}
	return onOffValue(n)
}
