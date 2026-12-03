package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/fosiodev/n9ctrl/internal/core"
	"github.com/spf13/cobra"
)

type Backup struct {
	Device     string         `json:"device"`
	ExportedAt string         `json:"exported_at"`
	Mode       string         `json:"mode,omitempty"`
	Settings   map[string]any `json:"settings"`
}

func newBackup(st core.State) Backup {
	b := Backup{
		Device:     deviceName,
		ExportedAt: time.Now().Format(time.RFC3339),
		Settings:   maps.Clone(st.Rec),
	}
	if st.Mode != nil {
		b.Mode = *st.Mode
	}
	return b
}

func backupJSON(st core.State) ([]byte, error) {
	data, err := json.MarshalIndent(newBackup(st), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func loadBackup(path string) (Backup, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Backup{}, "", err
	}
	var b Backup
	if err := json.Unmarshal(raw, &b); err != nil {
		return Backup{}, "", fmt.Errorf("invalid backup json: %w", err)
	}
	settings, targetMode, err := normalizeBackup(b)
	if err != nil {
		return Backup{}, "", err
	}
	b.Settings = settings
	return b, targetMode, nil
}

func newExportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "export [file.json]",
		Short: "Save current headset settings as JSON",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withState(cmd, func(_ *core.N9, st core.State) error {
				data, err := backupJSON(st)
				if err != nil {
					return err
				}

				if len(args) == 0 {
					_, err = cmd.OutOrStdout().Write(data)
					return err
				}

				path := args[0]
				if err := os.WriteFile(path, data, 0o644); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Exported %d settings to %s\n", len(st.Rec), path)
				return nil
			})
		},
	}
}

func newImportCmd() *cobra.Command {
	var dryRun, allowReboot bool
	cmd := &cobra.Command{
		Use:   "import [--dry-run] [--allow-reboot] <file.json>",
		Short: "Restore headset settings from a JSON backup",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, targetMode, err := loadBackup(args[0])
			if err != nil {
				return err
			}

			return withState(cmd, func(dev *core.N9, _ core.State) error {
				return applyBackup(cmd.Context(), dev, b, targetMode, dryRun, allowReboot, cmd.OutOrStdout(), cmd.ErrOrStderr())
			})
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show changes without applying")
	cmd.Flags().BoolVar(&allowReboot, "allow-reboot", false, "apply hires even if it reboots the headset")
	return cmd
}

// normalizeBackup validates a backup and converts values into the canonical
// int/bool/map representation used by the core package.
func normalizeBackup(b Backup) (map[string]any, string, error) {
	targetMode := strings.ToLower(strings.TrimSpace(b.Mode))
	if targetMode != "" {
		if _, ok := core.Modes[targetMode]; !ok {
			return nil, "", fmt.Errorf("backup contains unknown mode %q", b.Mode)
		}
	}

	out := make(map[string]any, len(b.Settings))
	for rawKey, value := range b.Settings {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		def, ok := knownSetting(key)
		if !ok {
			return nil, "", fmt.Errorf("backup contains unknown setting %q", rawKey)
		}

		if key == "mode" {
			mode, ok := value.(string)
			if !ok {
				return nil, "", fmt.Errorf("backup setting mode: expected string, got %T", value)
			}
			mode = strings.ToLower(strings.TrimSpace(mode))
			if _, ok := core.Modes[mode]; !ok {
				return nil, "", fmt.Errorf("backup contains unknown mode %q", value)
			}
			if targetMode == "" {
				targetMode = mode
			}
			continue
		}

		if def.readOnly {
			continue
		}

		normalized, err := normalizeSettingValue(key, def, value)
		if err != nil {
			return nil, "", fmt.Errorf("backup setting %s: %w", rawKey, err)
		}
		out[key] = normalized
	}

	return out, targetMode, nil
}

func normalizeSettingValue(key string, def settingDef, value any) (any, error) {
	switch def.kind {
	case settingBool:
		n, ok := numericValue(value)
		if !ok {
			return nil, fmt.Errorf("expected on/off value, got %T", value)
		}
		return boolInt(n), nil
	case settingInt:
		n, ok := numericValue(value)
		if !ok {
			return nil, fmt.Errorf("expected number, got %T", value)
		}
		if n < def.min || n > def.max {
			return nil, fmt.Errorf("value %d out of range %d..%d", n, def.min, def.max)
		}
		return n, nil
	case settingMode:
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("expected string, got %T", value)
		}
		s = strings.ToLower(strings.TrimSpace(s))
		if _, ok := core.Modes[s]; !ok {
			return nil, fmt.Errorf("unknown mode %q", value)
		}
		return s, nil
	case settingPair:
		m, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("expected object, got %T", value)
		}
		on, ok := numericValue(m["on"])
		if !ok {
			return nil, errors.New("missing on/off value")
		}
		sub, ok := numericValue(m[def.subField])
		if !ok {
			return nil, fmt.Errorf("missing %s value", def.subField)
		}
		if sub < def.subMin || sub > def.subMax {
			return nil, fmt.Errorf("%s value %d out of range %d..%d", def.subField, sub, def.subMin, def.subMax)
		}
		return map[string]any{"on": boolInt(on), def.subField: sub}, nil
	default:
		return nil, fmt.Errorf("setting %q has unsupported type", key)
	}
}

func boolInt(n int) int {
	if n != 0 {
		return 1
	}
	return 0
}

func applyBackup(ctx context.Context, dev *core.N9, b Backup, targetMode string, dryRun, allowReboot bool, out, errOut io.Writer) error {

	current := func(key string) (any, bool) {
		state := dev.State()
		if key == "mode" {
			if state.Mode == nil {
				return nil, false
			}
			return *state.Mode, true
		}
		v, ok := state.Rec[key]
		return v, ok
	}

	initialMode := ""
	if mode := dev.State().Mode; mode != nil {
		initialMode = *mode
	}

	keys := make([]string, 0, len(b.Settings))
	for key := range b.Settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	applyKey := func(key string, want any) error {
		if dryRun {
			cur, _ := current(key)
			fmt.Fprintf(out, "[dry-run] set %s = %s (was %s)\n", key, formatAny(key, want), formatAny(key, cur))
			return nil
		}

		ok, err := dev.SetResource(key, want)
		if err != nil {
			return fmt.Errorf("set %s: %w", key, err)
		}
		if !ok {
			fmt.Fprintf(errOut, "warn: %s was not confirmed by headset\n", key)
			return nil
		}
		fmt.Fprintf(out, "restored %s = %s\n", key, formatAny(key, want))
		return nil
	}

	// 1. Regular settings. Read-only values, source, filter levels and hires
	// are handled separately below.
	for _, key := range keys {
		switch key {
		case "battery", "mic_gain", "mode", "source", "anc_level", "amb_level", "hires":
			continue
		}

		want := b.Settings[key]
		if cur, ok := current(key); ok && valEqual(cur, want) {
			continue
		}
		if err := applyKey(key, want); err != nil {
			return err
		}
	}

	// 2. Filter levels require the matching filter to be active.
	restoreLevel := func(modeName, key string) error {
		want, ok := b.Settings[key]
		if !ok {
			return nil
		}
		if cur, exists := current(key); exists && valEqual(cur, want) {
			return nil
		}

		curMode := ""
		if mode := dev.State().Mode; mode != nil {
			curMode = *mode
		}

		if dryRun {
			cur, _ := current(key)
			if curMode != modeName {
				fmt.Fprintf(out, "[dry-run] switch mode=%s -> set %s = %s (was %s)\n", modeName, key, formatAny(key, want), formatAny(key, cur))
			} else {
				fmt.Fprintf(out, "[dry-run] set %s = %s (was %s)\n", key, formatAny(key, want), formatAny(key, cur))
			}
			return nil
		}
		if curMode != modeName {
			okMode, err := dev.SetMode(modeName)
			if err != nil {
				return err
			}
			if !okMode {
				return fmt.Errorf("headset did not confirm mode change to %s", modeName)
			}
			if err := waitCtx(ctx, 300*time.Millisecond); err != nil {
				return err
			}
		}
		return applyKey(key, want)
	}

	if err := restoreLevel("ambient", "amb_level"); err != nil {
		return err
	}
	if err := restoreLevel("anc", "anc_level"); err != nil {
		return err
	}

	if want, ok := b.Settings["source"]; ok {
		if cur, exists := current("source"); !exists || !valEqual(cur, want) {
			fmt.Fprintln(errOut, "skip source (changing it can drop the dongle link)")
		}
	}

	// 3. Restore the target noise mode (or the original one if the backup did
	// not store a mode).
	finalMode := targetMode
	if finalMode == "" {
		finalMode = initialMode
	}
	if finalMode != "" {
		curMode := ""
		if mode := dev.State().Mode; mode != nil {
			curMode = *mode
		}
		if curMode != finalMode {
			if dryRun {
				fmt.Fprintf(out, "[dry-run] set mode = %s\n", finalMode)
			} else {
				ok, err := dev.SetMode(finalMode)
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("headset did not confirm mode change to %s", finalMode)
				}
				fmt.Fprintf(out, "restored mode = %s\n", finalMode)
			}
		}
	}

	// 4. Hi-Res is applied last because changing it reboots the headset.
	if want, ok := b.Settings["hires"]; ok {
		cur, exists := current("hires")
		if exists && valEqual(cur, want) {
			return nil
		}
		if !allowReboot {
			fmt.Fprintf(errOut, "skip hires=%s (changing it reboots the headset; use --allow-reboot)\n", formatAny("hires", want))
			return nil
		}
		if dryRun {
			return applyKey("hires", want)
		}

		ok, err := dev.SetResource("hires", want)
		if err != nil {
			return fmt.Errorf("set hires: %w", err)
		}
		if !ok {
			fmt.Fprintln(errOut, "warn: hires was not confirmed by headset")
			return nil
		}
		fmt.Fprintf(out, "restored hires = %s\n", formatAny("hires", want))
		fmt.Fprintln(errOut, "Hi-Res audio changed; the headset will restart")
	}

	return nil
}

func formatAny(key string, value any) string {
	if value == nil {
		return "n/a"
	}
	if out, ok := formatSettingValue(key, value); ok {
		return out
	}
	return fmt.Sprintf("%v", value)
}

func valEqual(a, b any) bool {
	if ma, ok1 := a.(map[string]any); ok1 {
		mb, ok2 := b.(map[string]any)
		if !ok2 || len(ma) != len(mb) {
			return false
		}
		for k, va := range ma {
			vb, ok := mb[k]
			if !ok || !valEqual(va, vb) {
				return false
			}
		}
		return true
	}
	if ba, ok1 := asBoolOpt(a); ok1 {
		if bb, ok2 := asBoolOpt(b); ok2 {
			return ba == bb
		}
	}
	if fa, ok1 := asNumOpt(a); ok1 {
		if fb, ok2 := asNumOpt(b); ok2 {
			return fa == fb
		}
	}
	return a == b
}

func asBoolOpt(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

func asNumOpt(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

func waitCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
