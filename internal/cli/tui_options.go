package cli

import (
	"fmt"

	"github.com/fosiodev/n9ctrl/internal/core"
)

type tuiPickerOption struct {
	label  string
	detail string
	value  any
}

type tuiPicker struct {
	key      string
	title    string
	hint     string
	options  []tuiPickerOption
	selected int
	offset   int
}

func tuiOptionsFor(key string, st core.State) []tuiPickerOption {
	switch key {
	case wearKey:
		return []tuiPickerOption{
			{label: "Off", detail: "leave playback as it is", value: false},
			{label: "On", detail: "pause on removal and resume on wear", value: true},
		}
	case "mode":
		return []tuiPickerOption{
			{label: "ANC", detail: "active noise cancelling", value: "anc"},
			{label: "Ambient", detail: "transparency mode", value: "ambient"},
			{label: "Off", detail: "noise control off", value: "off"},
		}

	case "source":
		return []tuiPickerOption{
			{label: "Bluetooth", detail: "wireless source", value: 0},
			{label: "USB dongle", detail: "2.4 GHz dongle", value: 1},
			{label: "AUX", detail: "3.5 mm cable", value: 2},
		}

	case "anc_level", "amb_level":
		out := make([]tuiPickerOption, 0, 7)
		for level := 1; level <= 7; level++ {
			detail := ""
			switch level {
			case 1:
				detail = "lowest"
			case 7:
				detail = "highest"
			}
			out = append(out, tuiPickerOption{label: fmt.Sprintf("%d", level), detail: detail, value: level})
		}
		return out

	case "anc_adapt", "auto_comp", "eq_bass", "safesound", "limiter", "chat_opt", "voice_prompt":
		detail := tuiBoolDetail(key)
		return []tuiPickerOption{
			{label: "Off", detail: detail, value: 0},
			{label: "On", detail: detail, value: 1},
		}

	case "hires":
		return []tuiPickerOption{
			{label: "Off", detail: "headset restarts", value: 0},
			{label: "On", detail: "headset restarts", value: 1},
		}

	case "balance":
		level := 100
		if v, ok := st.Rec[key].(map[string]any); ok {
			if n, ok := numericValue(v["level"]); ok {
				level = n
			}
		}
		out := []tuiPickerOption{
			{label: "Off", detail: "balance disabled", value: map[string]any{"on": 0, "level": level}},
		}
		appendLevel := func(lvl int) {
			detail := ""
			switch lvl {
			case 84:
				detail = "left"
			case 100:
				detail = "centre"
			case 116:
				detail = "right"
			}
			out = append(out, tuiPickerOption{
				label:  fmt.Sprintf("On • %d", lvl),
				detail: detail,
				value:  map[string]any{"on": 1, "level": lvl},
			})
		}
		appendLevel(100)
		for lvl := 84; lvl <= 116; lvl++ {
			if lvl == 100 {
				continue
			}
			appendLevel(lvl)
		}
		return out

	case "audio3d":
		typ := 2
		if v, ok := st.Rec[key].(map[string]any); ok {
			if n, ok := numericValue(v["type"]); ok {
				typ = n
			}
		}
		return []tuiPickerOption{
			{label: "Off", detail: "spatial audio off", value: map[string]any{"on": 0, "type": typ}},
			{label: "On • Music", value: map[string]any{"on": 1, "type": 1}},
			{label: "On • Movie", value: map[string]any{"on": 1, "type": 2}},
			{label: "On • Game", value: map[string]any{"on": 1, "type": 3}},
		}

	case "audio_mode":
		return []tuiPickerOption{
			{label: "Entertainment", detail: "media profile", value: 8},
			{label: "Call", detail: "call profile", value: 9},
		}

	case "sound_effect":
		return []tuiPickerOption{
			{label: "Off / default", value: 4},
			{label: "Natural", value: 5},
			{label: "Treble+", value: 6},
			{label: "Bass+", value: 7},
		}

	case "mic_effect":
		return []tuiPickerOption{
			{label: "Off / default", value: 0},
			{label: "Natural", value: 1},
			{label: "Powerful", value: 2},
			{label: "Bright", value: 3},
		}

	case "auto_off":
		min := 30
		if v, ok := st.Rec[key].(map[string]any); ok {
			if n, ok := numericValue(v["min"]); ok {
				min = n
			}
		}
		out := []tuiPickerOption{
			{label: "Off", detail: "timer disabled", value: map[string]any{"on": 0, "min": min}},
		}
		for _, minutes := range []int{5, 10, 15, 20, 30, 45, 60, 90, 120, 180, 240, 360, 480, 720, 1092} {
			out = append(out, tuiPickerOption{
				label: fmt.Sprintf("On • %d min", minutes),
				value: map[string]any{"on": 1, "min": minutes},
			})
		}
		return out

	case "smart_talk":
		latency := 5
		if v, ok := st.Rec[key].(map[string]any); ok {
			if n, ok := numericValue(v["latency"]); ok {
				latency = n
			}
		}
		out := []tuiPickerOption{
			{label: "Off", detail: "smart talk disabled", value: map[string]any{"on": 0, "latency": latency}},
		}
		for _, delay := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 15, 20, 30} {
			out = append(out, tuiPickerOption{
				label:  fmt.Sprintf("On • %d", delay),
				detail: "delay",
				value:  map[string]any{"on": 1, "latency": delay},
			})
		}
		return out
	}

	if def, ok := knownSetting(key); ok && def.kind == settingBool {
		detail := tuiBoolDetail(key)
		return []tuiPickerOption{
			{label: "Off", detail: detail, value: 0},
			{label: "On", detail: detail, value: 1},
		}
	}
	return nil
}

func tuiBoolDetail(key string) string {
	switch key {
	case "anc_adapt":
		return "automatic ANC level"
	case "auto_comp":
		return "compensates for fit"
	case "eq_bass":
		return "dynamic EQ at low volume"
	case "safesound":
		return "maximum volume limit"
	case "limiter":
		return "call mode level optimizer"
	case "chat_opt":
		return "chat optimization"
	case "voice_prompt":
		return "spoken notifications"
	default:
		return ""
	}
}

func tuiPickerHint(key string) string {
	switch key {
	case wearKey:
		return "Control playback on this computer."
	case "mode":
		return "Choose the active noise-control mode."
	case "source":
		return "Choose the active audio source. Bluetooth can drop the dongle link."
	case "anc_level", "amb_level":
		return "Choose the level for the active filter (1 = lowest, 7 = highest)."
	case "hires":
		return "Changing this setting restarts the headset."
	case "balance":
		return "Choose off, or an on level from 84 (left) to 116 (right)."
	case "audio3d":
		return "Choose off, or a spatial audio type."
	case "auto_off":
		return "Choose off, or an auto power-off timeout."
	case "smart_talk":
		return "Choose off, or a Smart Talk delay."
	case "audio_mode":
		return "Choose the audio profile."
	case "sound_effect":
		return "Choose the call sound profile."
	case "mic_effect":
		return "Choose the call voice profile."
	default:
		if def, ok := knownSetting(key); ok {
			if def.kind == settingBool {
				return "Choose on or off."
			}
			return def.hint
		}
		return ""
	}
}

func (m tuiModel) currentValue(key string) (any, bool) {
	if key == wearKey {
		// A mixed runtime/autostart state can be reconciled in either direction.
		if m.wear.label() == "on" {
			return true, true
		}
		if m.wear.label() == "off" {
			return false, true
		}
		return nil, false
	}
	st := m.state
	switch key {
	case "battery":
		if st.Battery == nil {
			return nil, false
		}
		return *st.Battery, true
	case "mode":
		if st.Mode == nil {
			return nil, false
		}
		return *st.Mode, true
	default:
		v, ok := st.Rec[key]
		return v, ok
	}
}

func tuiOptionText(opt tuiPickerOption) string {
	if opt.detail == "" {
		return opt.label
	}
	return opt.label + " — " + opt.detail
}

func tuiSettingTitle(key string) string {
	label := tuiSettingLabels[key]
	if label == "" || label == key {
		return key
	}
	return label + " [" + key + "]"
}
