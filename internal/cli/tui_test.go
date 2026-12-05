package cli

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/fosiodev/n9ctrl/internal/core"
)

func TestBuildTUIRowsCoversAllSettings(t *testing.T) {
	rows := buildTUIRows()
	seen := map[string]int{}
	for _, row := range rows {
		if row.header {
			continue
		}
		seen[row.key]++
	}
	for _, key := range settingOrder {
		if seen[key] != 1 {
			t.Errorf("key %q appears %d times in the TUI, want 1", key, seen[key])
		}
	}
	if seen[wearKey] != 1 {
		t.Fatalf("want exactly one desktop auto-pause row")
	}
	delete(seen, wearKey)
	if len(seen) != len(settingOrder) {
		t.Errorf("TUI has %d settings, want %d", len(seen), len(settingOrder))
	}
}

func TestTUIRendersMainAndOverlays(t *testing.T) {
	battery := 80
	mode := "anc"
	m := newTUIModel(nil)
	m.width = 100
	m.height = 30
	m.state = core.State{
		Dongle:    true,
		Headset:   true,
		Battery:   &battery,
		Mode:      &mode,
		RecLoaded: true,
		Rec: map[string]any{
			"source":       1,
			"anc_level":    5,
			"amb_level":    7,
			"anc_adapt":    0,
			"auto_comp":    0,
			"balance":      map[string]any{"on": 1, "level": 100},
			"hires":        1,
			"audio3d":      map[string]any{"on": 1, "type": 2},
			"eq_bass":      0,
			"safesound":    0,
			"limiter":      0,
			"audio_mode":   8,
			"sound_effect": 4,
			"mic_effect":   1,
			"mic_gain":     0,
			"chat_opt":     0,
			"smart_talk":   map[string]any{"on": 1, "latency": 5},
			"voice_prompt": 0,
			"auto_off":     map[string]any{"on": false, "min": 30},
		},
	}
	m.cursor = m.firstSelectable()

	main := m.View()
	for _, want := range []string{"n9ctrl", "AKG N9 Hybrid", "Noise control", "Battery", "80%", "ANC level", "Audio source"} {
		if !strings.Contains(main, want) {
			t.Errorf("main view does not contain %q", want)
		}
	}

	small := m
	small.width = 50
	small.height = 20
	if got := small.View(); strings.Contains(got, "Terminal too small") {
		t.Errorf("50x20 should be usable: %q", got)
	}

	m.overlay = overlayHelp
	if got := m.View(); !strings.Contains(got, "Help") || !strings.Contains(got, "quit") {
		t.Errorf("help overlay looks wrong: %q", got)
	}

	m.overlay = overlayPicker
	m.picker = tuiPicker{
		key:      "balance",
		title:    "Choose L/R balance",
		hint:     tuiPickerHint("balance"),
		options:  tuiOptionsFor("balance", m.state),
		selected: 0,
	}
	if got := m.View(); !strings.Contains(got, "Choose L/R balance") || !strings.Contains(got, "Off") || !strings.Contains(got, "selected") {
		t.Errorf("picker overlay looks wrong: %q", got)
	}

	m.overlay = overlayExport
	m.input.SetValue("backup.json")
	if got := m.View(); !strings.Contains(got, "Export settings") || !strings.Contains(got, "backup.json") {
		t.Errorf("export overlay looks wrong: %q", got)
	}

	m.overlay = overlayImport
	m.input.SetValue("backup.json")
	if got := m.View(); !strings.Contains(got, "Import settings") || !strings.Contains(got, "ctrl+r") {
		t.Errorf("import overlay looks wrong: %q", got)
	}

	m.overlay = overlayImportPreview
	m.importPath = "backup.json"
	m.previewText = "[dry-run] set mode = anc"
	if got := m.View(); !strings.Contains(got, "Import preview") || !strings.Contains(got, "[dry-run]") {
		t.Errorf("import preview overlay looks wrong: %q", got)
	}

	m.overlay = overlayConfirmHires
	m.pendingValue = 0
	if got := m.View(); !strings.Contains(got, "Reboot required") {
		t.Errorf("hires confirm overlay looks wrong: %q", got)
	}

	m.overlay = overlayResult
	m.resultTitle = "Result"
	m.resultText = "restored sound_effect = 5"
	if got := m.View(); !strings.Contains(got, "Result") || !strings.Contains(got, "sound_effect") {
		t.Errorf("result overlay looks wrong: %q", got)
	}
}

func TestTUIPickerOptions(t *testing.T) {
	state := core.State{Rec: map[string]any{
		"balance":    map[string]any{"on": 1, "level": 100},
		"audio3d":    map[string]any{"on": 0, "type": 2},
		"auto_off":   map[string]any{"on": false, "min": 30},
		"smart_talk": map[string]any{"on": 0, "latency": 5},
	}}

	tests := []struct {
		key  string
		want int
	}{
		{"mode", 3},
		{"source", 3},
		{"anc_level", 7},
		{"anc_adapt", 2},
		{"hires", 2},
		{"balance", 34},
		{"audio3d", 4},
		{"audio_mode", 2},
		{"sound_effect", 4},
		{"mic_effect", 4},
		{"auto_off", 16},
		{"smart_talk", 15},
		{"mic_gain", 0},
	}
	for _, tt := range tests {
		if got := len(tuiOptionsFor(tt.key, state)); got != tt.want {
			t.Errorf("tuiOptionsFor(%q) has %d options, want %d", tt.key, got, tt.want)
		}
	}
}

func TestTUIPickerSelectsCurrentValue(t *testing.T) {
	mode := "anc"
	m := newTUIModel(nil)
	m.width = 100
	m.height = 30
	m.state = core.State{Mode: &mode, RecLoaded: true, Rec: map[string]any{}}
	for i, row := range m.rows {
		if row.key == "mode" {
			m.cursor = i
			break
		}
	}

	updated, cmd := m.startPicker()
	if cmd != nil {
		t.Fatalf("startPicker returned a command, want nil")
	}
	if updated.overlay != overlayPicker {
		t.Fatalf("overlay = %v, want picker", updated.overlay)
	}
	if len(updated.picker.options) != 3 || updated.picker.selected != 0 {
		t.Fatalf("picker = %#v, want ANC selected", updated.picker)
	}
	if updated.picker.options[updated.picker.selected].value != "anc" {
		t.Fatalf("selected value = %#v, want anc", updated.picker.options[updated.picker.selected].value)
	}
	if !strings.Contains(updated.picker.title, "[mode]") {
		t.Fatalf("picker title = %q, want CLI key", updated.picker.title)
	}
}

func TestTUISelectedHintIncludesCLIKey(t *testing.T) {
	m := newTUIModel(nil)
	m.width = 100
	m.height = 30
	m.state = core.State{RecLoaded: true, Rec: map[string]any{"mic_effect": 0}}
	for i, row := range m.rows {
		if row.key == "mic_effect" {
			m.cursor = i
			break
		}
	}

	hint := m.renderStatusLine()
	if !strings.Contains(hint, "[mic_effect]") {
		t.Fatalf("hint = %q, want CLI key", hint)
	}
}

func TestTUIPickerApplyCurrentDoesNotWrite(t *testing.T) {
	mode := "anc"
	m := newTUIModel(nil)
	m.width = 100
	m.height = 30
	m.state = core.State{Mode: &mode, RecLoaded: true, Rec: map[string]any{}}
	for i, row := range m.rows {
		if row.key == "mode" {
			m.cursor = i
			break
		}
	}

	updated, _ := m.startPicker()
	updated, cmd := updated.applyPicker()
	if cmd != nil {
		t.Fatal("applying the current value should not run a command")
	}
	if updated.overlay != overlayNone {
		t.Fatalf("overlay = %v, want none", updated.overlay)
	}
	if !strings.Contains(updated.status, "already") {
		t.Fatalf("status = %q, want already message", updated.status)
	}
}

func TestTUINavigationSkipsHeaders(t *testing.T) {
	m := newTUIModel(nil)
	if m.rows[m.cursor].key != "battery" {
		t.Fatalf("first selectable = %q, want battery", m.rows[m.cursor].key)
	}
	m.moveCursor(1)
	if m.rows[m.cursor].key != "source" {
		t.Fatalf("after moving down = %q, want source", m.rows[m.cursor].key)
	}
	m.moveCursor(1)
	if m.rows[m.cursor].key != "mode" {
		t.Fatalf("after crossing header = %q, want mode", m.rows[m.cursor].key)
	}
	m.moveCursorToLast()
	if got := m.rows[m.cursor].key; got != "auto_off" {
		t.Fatalf("last selectable = %q, want auto_off", got)
	}
}

func TestTUIHintsFitWidth(t *testing.T) {
	m := newTUIModel(nil)
	m.width = 50
	m.height = 20

	footer := m.renderFooter()
	if width := lipgloss.Width(footer); width > m.width {
		t.Fatalf("footer width = %d, want <= %d", width, m.width)
	}
	for _, want := range []string{"↑/↓", "enter", "?", "q"} {
		if !strings.Contains(footer, want) {
			t.Errorf("footer does not contain %q: %q", want, footer)
		}
	}

	hints := renderHints(20, " • ",
		tuiHint{"enter", "apply"},
		tuiHint{"esc", "cancel"},
		tuiHint{"j/k", "scroll"},
	)
	if width := lipgloss.Width(hints); width > 20 {
		t.Fatalf("hint width = %d, want <= 20", width)
	}
}

func TestScrollTextAndTruncate(t *testing.T) {
	text := "one\ntwo\nthree\nfour"
	if got := scrollText(text, 1, 2); got != "two\nthree" {
		t.Fatalf("scrollText = %q", got)
	}
	if got := scrollText(text, 99, 2); got != "three\nfour" {
		t.Fatalf("scrollText clamped = %q", got)
	}
	if got := truncatePlain("abcdef", 4); got != "abc…" {
		t.Fatalf("truncatePlain = %q", got)
	}
}
