package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestParseSetting(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		args    []string
		want    any
		wantErr bool
	}{
		{name: "anc level", key: "anc_level", args: []string{"5"}, want: 5},
		{name: "anc level out of range", key: "anc_level", args: []string{"8"}, wantErr: true},
		{name: "bool on", key: "anc_adapt", args: []string{"on"}, want: 1},
		{name: "bool false", key: "anc_adapt", args: []string{"false"}, want: 0},
		{name: "pair with named type", key: "audio3d", args: []string{"on", "movie"}, want: map[string]any{"on": 1, "type": 2}},
		{name: "pair with numeric type", key: "audio3d", args: []string{"off", "3"}, want: map[string]any{"on": 0, "type": 3}},
		{name: "audio mode named", key: "audio_mode", args: []string{"entertainment"}, want: 8},
		{name: "sound effect named", key: "sound_effect", args: []string{"bass+"}, want: 7},
		{name: "mic effect named", key: "mic_effect", args: []string{"bright"}, want: 3},
		{name: "source named", key: "source", args: []string{"bt"}, want: 0},
		{name: "source numeric", key: "source", args: []string{"2"}, want: 2},
		{name: "auto off", key: "auto_off", args: []string{"on", "30"}, want: map[string]any{"on": 1, "min": 30}},
		{name: "auto off too long", key: "auto_off", args: []string{"on", "1093"}, wantErr: true},
		{name: "balance", key: "balance", args: []string{"on", "100"}, want: map[string]any{"on": 1, "level": 100}},
		{name: "balance out of range", key: "balance", args: []string{"on", "20"}, wantErr: true},
		{name: "read only", key: "mic_gain", args: []string{"5"}, wantErr: true},
		{name: "unknown", key: "nope", args: []string{"1"}, wantErr: true},
		{name: "missing value", key: "audio3d", args: []string{"on"}, wantErr: true},
		{name: "mode", key: "mode", args: []string{"ambient"}, want: "ambient"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSetting(tt.key, tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseSetting(%q, %v) = %v, want error", tt.key, tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSetting(%q, %v): %v", tt.key, tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parseSetting(%q, %v) = %#v, want %#v", tt.key, tt.args, got, tt.want)
			}
		})
	}
}

func TestNormalizeBackup(t *testing.T) {
	b := Backup{
		Mode: "anc",
		Settings: map[string]any{
			"mic_gain": 10,
			"source":   float64(1),
			"hires":    true,
			"balance":  map[string]any{"on": true, "level": float64(100)},
			"audio3d":  map[string]any{"on": float64(0), "type": float64(2)},
			"auto_off": map[string]any{"on": true, "min": float64(30)},
		},
	}

	got, mode, err := normalizeBackup(b)
	if err != nil {
		t.Fatal(err)
	}
	if mode != "anc" {
		t.Fatalf("mode = %q, want anc", mode)
	}
	if _, ok := got["mic_gain"]; ok {
		t.Fatal("mic_gain should be dropped from a backup")
	}
	if got["source"] != 1 {
		t.Fatalf("source = %#v, want 1", got["source"])
	}
	if got["hires"] != 1 {
		t.Fatalf("hires = %#v, want 1", got["hires"])
	}
	wantBalance := map[string]any{"on": 1, "level": 100}
	if !reflect.DeepEqual(got["balance"], wantBalance) {
		t.Fatalf("balance = %#v, want %#v", got["balance"], wantBalance)
	}
}

func TestNormalizeBackupRejectsUnknownSetting(t *testing.T) {
	_, _, err := normalizeBackup(Backup{Settings: map[string]any{"whatever": 1}})
	if err == nil || !strings.Contains(err.Error(), "unknown setting") {
		t.Fatalf("err = %v, want unknown setting error", err)
	}
}

func TestRootRejectsUnknownCommand(t *testing.T) {
	root := newRootCmd()
	root.SetArgs([]string{"frobnicate"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("err = %v, want unknown command error", err)
	}
}

func TestFormatSettingValueLabels(t *testing.T) {
	tests := []struct {
		key   string
		value any
		want  string
	}{
		{"battery", 80, "80%"},
		{"source", 1, "1 (USB Dongle)"},
		{"audio_mode", 8, "8 (entertainment)"},
		{"audio_mode", 9, "9 (call)"},
		{"sound_effect", 4, "4 (off/default)"},
		{"sound_effect", 5, "5 (natural)"},
		{"sound_effect", 6, "6 (treble+)"},
		{"sound_effect", 7, "7 (bass+)"},
		{"mic_effect", 0, "0 (off/default)"},
		{"mic_effect", 2, "2 (powerful)"},
		{"audio3d", map[string]any{"on": 1, "type": 2}, "on (movie)"},
		{"audio3d", map[string]any{"on": 0, "type": 2}, "off (type movie)"},
		{"balance", map[string]any{"on": 1, "level": 100}, "on (100, centre)"},
		{"balance", map[string]any{"on": 0, "level": 84}, "off (84, left)"},
		{"smart_talk", map[string]any{"on": 1, "latency": 5}, "on (delay 5)"},
		{"auto_off", map[string]any{"on": true, "min": 30}, "on (30 min)"},
		{"auto_off", map[string]any{"on": false, "min": 30}, "off (30 min)"},
	}

	for _, tt := range tests {
		got, ok := formatSettingValue(tt.key, tt.value)
		if !ok {
			t.Errorf("formatSettingValue(%q, %#v) failed", tt.key, tt.value)
			continue
		}
		if got != tt.want {
			t.Errorf("formatSettingValue(%q, %#v) = %q, want %q", tt.key, tt.value, got, tt.want)
		}
	}
}

func TestCompletionForSetValues(t *testing.T) {
	values, directive := completeSetArgs(nil, []string{"audio3d", "on"}, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive = %d, want %d", directive, cobra.ShellCompDirectiveNoFileComp)
	}
	for _, want := range []string{"music", "movie", "game", "1", "2", "3"} {
		if !contains(values, want) {
			t.Fatalf("completion values %v do not contain %q", values, want)
		}
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
