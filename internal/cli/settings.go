package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fosiodev/n9ctrl/internal/core"
	"github.com/spf13/cobra"
)

type settingKind int

const (
	settingBool settingKind = iota
	settingInt
	settingPair
	settingMode
)

type settingDef struct {
	key        string
	kind       settingKind
	readOnly   bool
	min        int
	max        int
	aliases    map[string]int
	subField   string
	subMin     int
	subMax     int
	subAliases map[string]int
	hint       string
}

func init() {
	for key, def := range settings {
		def.key = key
		settings[key] = def
	}
}

var settingOrder = []string{
	"battery", "mode", "source",
	"anc_level", "amb_level", "anc_adapt", "auto_comp", "balance",
	"hires", "audio3d", "eq_bass", "safesound", "limiter", "audio_mode", "sound_effect",
	"mic_effect", "mic_gain", "chat_opt", "smart_talk", "voice_prompt", "auto_off",
}

var settings = map[string]settingDef{
	"battery": {kind: settingInt, readOnly: true, min: 0, max: 100, hint: "0-100 (%)"},
	"mode":    {kind: settingMode, hint: "anc, ambient, off"},
	"source": {
		kind:    settingInt,
		min:     0,
		max:     2,
		aliases: map[string]int{"bt": 0, "bluetooth": 0, "dongle": 1, "usb": 1, "aux": 2, "3.5": 2},
		hint:    "bt|dongle|aux or 0-2",
	},

	"anc_level": {kind: settingInt, min: 1, max: 7, hint: "1-7"},
	"amb_level": {kind: settingInt, min: 1, max: 7, hint: "1-7"},
	"anc_adapt": {kind: settingBool, hint: "on|off"},
	"auto_comp": {kind: settingBool, hint: "on|off"},
	"balance": {
		kind:     settingPair,
		subField: "level",
		subMin:   84,
		subMax:   116,
		hint:     "<on|off> <84-116>",
	},

	"hires": {
		kind:     settingBool,
		hint:     "on|off (reboots the headset)",
		readOnly: false,
	},
	"audio3d": {
		kind:       settingPair,
		subField:   "type",
		subMin:     1,
		subMax:     3,
		subAliases: map[string]int{"music": 1, "movie": 2, "game": 3},
		hint:       "<on|off> <music|movie|game|1-3>",
	},
	"eq_bass":   {kind: settingBool, hint: "on|off"},
	"safesound": {kind: settingBool, hint: "on|off"},
	"limiter":   {kind: settingBool, hint: "on|off"},
	"audio_mode": {
		kind:    settingInt,
		min:     8,
		max:     9,
		aliases: map[string]int{"entertainment": 8, "call": 9},
		hint:    "entertainment|call or 8-9",
	},
	"sound_effect": {
		kind:    settingInt,
		min:     4,
		max:     7,
		aliases: map[string]int{"off": 4, "default": 4, "natural": 5, "treble": 6, "treble+": 6, "bass": 7, "bass+": 7},
		hint:    "off|default|natural|treble+|bass+ or 4-7",
	},

	"mic_effect": {
		kind:    settingInt,
		min:     0,
		max:     3,
		aliases: map[string]int{"off": 0, "default": 0, "natural": 1, "powerful": 2, "bright": 3},
		hint:    "off|default|natural|powerful|bright or 0-3",
	},
	"mic_gain":     {kind: settingInt, readOnly: true, hint: "read-only"},
	"chat_opt":     {kind: settingBool, hint: "on|off"},
	"smart_talk":   {kind: settingPair, subField: "latency", subMin: 0, subMax: 255, hint: "<on|off> <delay>"},
	"voice_prompt": {kind: settingBool, hint: "on|off"},
	"auto_off": {
		kind:     settingPair,
		subField: "min",
		subMin:   0,
		subMax:   1092,
		hint:     "<on|off> <minutes, max 1092>",
	},
}

var onOffCompletions = []string{"on", "off", "true", "false", "1", "0"}

func knownSetting(key string) (settingDef, bool) {
	def, ok := settings[strings.ToLower(strings.TrimSpace(key))]
	return def, ok
}

func settingKeys(writableOnly bool) []string {
	out := make([]string, 0, len(settingOrder))
	for _, key := range settingOrder {
		def := settings[key]
		if writableOnly && def.readOnly {
			continue
		}
		out = append(out, key)
	}
	return out
}

func parseSetting(key string, args []string) (any, error) {
	def, ok := knownSetting(key)
	if !ok {
		return nil, fmt.Errorf("unknown setting %q", key)
	}
	if def.readOnly {
		return nil, fmt.Errorf("setting %q is read-only", key)
	}

	switch def.kind {
	case settingBool:
		if len(args) != 1 {
			return nil, settingUsageError(key, def)
		}
		return parseOnOff(args[0])
	case settingInt:
		if len(args) != 1 {
			return nil, settingUsageError(key, def)
		}
		return def.parseInt(args[0])
	case settingMode:
		if len(args) != 1 {
			return nil, settingUsageError(key, def)
		}
		mode := strings.ToLower(strings.TrimSpace(args[0]))
		if _, ok := core.Modes[mode]; !ok {
			return nil, fmt.Errorf("invalid mode %q (want anc, ambient or off)", args[0])
		}
		return mode, nil
	case settingPair:
		if len(args) != 2 {
			return nil, settingUsageError(key, def)
		}
		on, err := parseOnOff(args[0])
		if err != nil {
			return nil, err
		}
		sub, err := def.parseSub(args[1])
		if err != nil {
			return nil, err
		}
		return map[string]any{"on": on, def.subField: sub}, nil
	default:
		return nil, fmt.Errorf("setting %q has unsupported type", key)
	}
}

func settingUsageError(key string, def settingDef) error {
	if def.hint == "" {
		return fmt.Errorf("usage: %s set %s <value>", commandName, key)
	}
	return fmt.Errorf("usage: %s set %s %s", commandName, key, def.hint)
}

func (d settingDef) parseInt(raw string) (int, error) {
	return parseNamedInt(raw, d.key, d.min, d.max, d.aliases)
}

func (d settingDef) parseSub(raw string) (int, error) {
	return parseNamedInt(raw, d.key+"."+d.subField, d.subMin, d.subMax, d.subAliases)
}

func parseNamedInt(raw, label string, minValue, maxValue int, aliases map[string]int) (int, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if v, ok := aliases[s]; ok {
		return v, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q for %s (want %s)", raw, label, valueRangeHint(minValue, maxValue, aliases))
	}
	if v < minValue || v > maxValue {
		return 0, fmt.Errorf("value %d out of range for %s (want %s)", v, label, valueRangeHint(minValue, maxValue, aliases))
	}
	return v, nil
}

func valueRangeHint(minValue, maxValue int, aliases map[string]int) string {
	if len(aliases) == 0 {
		return fmt.Sprintf("%d-%d", minValue, maxValue)
	}
	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, name)
	}
	slices.Sort(names)
	return fmt.Sprintf("%s or %d-%d", strings.Join(names, "|"), minValue, maxValue)
}

func parseOnOff(raw string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "true", "1", "yes", "enable", "enabled":
		return 1, nil
	case "off", "false", "0", "no", "disable", "disabled":
		return 0, nil
	default:
		return 0, fmt.Errorf("invalid on/off value %q (want on, off, true, false, 1 or 0)", raw)
	}
}

func onOffValue(v int) string {
	if v != 0 {
		return "on"
	}
	return "off"
}

func formatSettingValue(key string, value any) (string, bool) {
	def, ok := knownSetting(key)
	if !ok {
		return "", false
	}

	switch def.kind {
	case settingBool:
		n, ok := numericValue(value)
		if !ok {
			return "", false
		}
		return onOffValue(n), true
	case settingInt:
		n, ok := numericValue(value)
		if !ok {
			return "", false
		}
		switch key {
		case "battery":
			return fmt.Sprintf("%d%%", n), true
		case "source":
			return formatSource(n), true
		case "audio_mode":
			return fmt.Sprintf("%d (%s)", n, audioModeName(n)), true
		case "sound_effect":
			return fmt.Sprintf("%d (%s)", n, soundEffectName(n)), true
		case "mic_effect":
			return fmt.Sprintf("%d (%s)", n, micEffectName(n)), true
		default:
			return strconv.Itoa(n), true
		}
	case settingMode:
		s, ok := value.(string)
		return s, ok
	case settingPair:
		m, ok := value.(map[string]any)
		if !ok {
			return "", false
		}
		on, ok := numericValue(m["on"])
		if !ok {
			return "", false
		}
		sub, ok := numericValue(m[def.subField])
		if !ok {
			return "", false
		}
		return formatPairSetting(key, on, sub), true
	default:
		return "", false
	}
}

func formatPairSetting(key string, on, sub int) string {
	state := onOffValue(on)
	switch key {
	case "audio3d":
		kind := audio3dTypeName(sub)
		if on == 0 {
			return fmt.Sprintf("off (type %s)", kind)
		}
		return fmt.Sprintf("on (%s)", kind)
	case "balance":
		if side := balanceSide(sub); side != "" {
			return fmt.Sprintf("%s (%d, %s)", state, sub, side)
		}
		return fmt.Sprintf("%s (%d)", state, sub)
	case "smart_talk":
		return fmt.Sprintf("%s (delay %d)", state, sub)
	case "auto_off":
		return fmt.Sprintf("%s (%d min)", state, sub)
	default:
		return fmt.Sprintf("%s %d", state, sub)
	}
}

func audioModeName(n int) string {
	switch n {
	case 8:
		return "entertainment"
	case 9:
		return "call"
	default:
		return "unknown"
	}
}

func soundEffectName(n int) string {
	switch n {
	case 4:
		return "off/default"
	case 5:
		return "natural"
	case 6:
		return "treble+"
	case 7:
		return "bass+"
	default:
		return "unknown"
	}
}

func micEffectName(n int) string {
	switch n {
	case 0:
		return "off/default"
	case 1:
		return "natural"
	case 2:
		return "powerful"
	case 3:
		return "bright"
	default:
		return "unknown"
	}
}

func audio3dTypeName(n int) string {
	switch n {
	case 1:
		return "music"
	case 2:
		return "movie"
	case 3:
		return "game"
	default:
		return "unknown"
	}
}

func balanceSide(n int) string {
	switch {
	case n == 100:
		return "centre"
	case n >= 84 && n < 100:
		return "left"
	case n > 100 && n <= 116:
		return "right"
	default:
		return ""
	}
}

func numericValue(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

func completeGetKeys(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) != 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return settingKeys(false), cobra.ShellCompDirectiveNoFileComp
}

func completeSetArgs(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return settingKeys(true), cobra.ShellCompDirectiveNoFileComp
	}

	key := strings.ToLower(args[0])
	def, ok := knownSetting(key)
	if !ok || def.readOnly {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	switch def.kind {
	case settingBool:
		if len(args) == 1 {
			return onOffCompletions, cobra.ShellCompDirectiveNoFileComp
		}
	case settingInt:
		if len(args) == 1 {
			return intCompletions(def.min, def.max, def.aliases), cobra.ShellCompDirectiveNoFileComp
		}
	case settingMode:
		if len(args) == 1 {
			return []string{"anc", "ambient", "off"}, cobra.ShellCompDirectiveNoFileComp
		}
	case settingPair:
		if len(args) == 1 {
			return onOffCompletions, cobra.ShellCompDirectiveNoFileComp
		}
		if len(args) == 2 {
			if key == "auto_off" {
				return []string{"15", "30", "60", "120", "240", "480", "720", "1092"}, cobra.ShellCompDirectiveNoFileComp
			}
			if key == "smart_talk" {
				return []string{"0", "1", "2", "3", "5", "10"}, cobra.ShellCompDirectiveNoFileComp
			}
			return intCompletions(def.subMin, def.subMax, def.subAliases), cobra.ShellCompDirectiveNoFileComp
		}
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

func intCompletions(minValue, maxValue int, aliases map[string]int) []string {
	out := make([]string, 0, len(aliases)+maxValue-minValue+1)
	for name := range aliases {
		out = append(out, name)
	}
	slices.Sort(out)
	for v := minValue; v <= maxValue; v++ {
		out = append(out, strconv.Itoa(v))
	}
	return out
}

// completeMode completes the optional mode command argument.
func completeMode(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) != 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return []string{"anc", "ambient", "off"}, cobra.ShellCompDirectiveNoFileComp
}

// completeSource completes the optional source command argument.
func completeSource(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) != 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	def := settings["source"]
	return intCompletions(def.min, def.max, def.aliases), cobra.ShellCompDirectiveNoFileComp
}

func parseSource(raw string) (int, error) {
	return settings["source"].parseInt(raw)
}

func sourceName(n int) string {
	switch n {
	case 0:
		return "Bluetooth"
	case 1:
		return "USB Dongle"
	case 2:
		return "AUX"
	default:
		return "unknown"
	}
}

func formatSource(n int) string {
	return fmt.Sprintf("%d (%s)", n, sourceName(n))
}
