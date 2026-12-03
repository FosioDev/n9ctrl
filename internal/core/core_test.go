package core

import (
	"reflect"
	"testing"
)

func TestGetByKeyCoversSettings(t *testing.T) {
	keys := []string{
		"anc_adapt", "auto_comp", "anc_level", "amb_level",
		"mic_effect", "sound_effect", "audio_mode",
		"auto_off", "audio3d", "safesound", "chat_opt", "limiter",
		"eq_bass", "smart_talk", "hires", "mic_gain", "balance",
		"source", "voice_prompt",
	}
	for _, key := range keys {
		if _, ok := getByKey[key]; !ok {
			t.Errorf("getByKey is missing %q", key)
		}
	}

	group := getByKey["mic_effect"]
	for _, key := range []string{"sound_effect", "audio_mode"} {
		if getByKey[key] != group {
			t.Errorf("%s should share the voice read group", key)
		}
	}
}

func TestNormalizeResourceValue(t *testing.T) {
	tests := []struct {
		key   string
		value any
		want  any
	}{
		{"safesound", true, 1},
		{"source", float64(1), 1},
		{"hires", false, 0},
		{"balance", map[string]any{"on": true, "level": float64(100)}, map[string]any{"on": 1, "level": 100}},
		{"auto_off", map[string]any{"on": false, "min": float64(30)}, map[string]any{"on": 0, "min": 30}},
	}
	for _, tt := range tests {
		got := normalizeResourceValue(tt.key, tt.value)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("normalizeResourceValue(%q, %#v) = %#v, want %#v", tt.key, tt.value, got, tt.want)
		}
	}
}
