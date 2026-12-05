package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The TUI intentionally uses only the terminal's ANSI palette (base16-style
// colours). No truecolour hex values are used, so themes keep working.
var (
	ansiMuted   = lipgloss.Color("8")
	ansiRed     = lipgloss.Color("1")
	ansiGreen   = lipgloss.Color("2")
	ansiYellow  = lipgloss.Color("3")
	ansiBlue    = lipgloss.Color("4")
	ansiCyan    = lipgloss.Color("6")
	ansiMagenta = lipgloss.Color("5")

	styleTitle    = lipgloss.NewStyle().Bold(true).Foreground(ansiMagenta)
	styleAccent   = lipgloss.NewStyle().Foreground(ansiBlue)
	styleKey      = lipgloss.NewStyle().Bold(true).Foreground(ansiCyan)
	styleMuted    = lipgloss.NewStyle().Foreground(ansiMuted)
	styleGroup    = lipgloss.NewStyle().Bold(true).Foreground(ansiCyan)
	styleError    = lipgloss.NewStyle().Bold(true).Foreground(ansiRed)
	styleSuccess  = lipgloss.NewStyle().Foreground(ansiGreen)
	styleWarning  = lipgloss.NewStyle().Foreground(ansiYellow)
	styleSelected = lipgloss.NewStyle().Reverse(true).Bold(true)
	styleCursor   = lipgloss.NewStyle().Reverse(true)
	styleModal    = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ansiBlue).
			Padding(1, 2)
)

type tuiHint struct {
	key  string
	desc string
}

type tuiRow struct {
	header bool
	title  string
	key    string
	label  string
}

var tuiSettingLabels = map[string]string{
	wearKey:        "Auto-pause and resume",
	"battery":      "Battery",
	"mode":         "Noise mode",
	"source":       "Audio source",
	"anc_level":    "ANC level",
	"amb_level":    "Ambient level",
	"anc_adapt":    "Adaptive ANC",
	"auto_comp":    "Auto compensation",
	"balance":      "L/R balance",
	"hires":        "Hi-Res audio",
	"audio3d":      "Spatial audio",
	"eq_bass":      "Low-volume dynamic EQ",
	"safesound":    "Safe sound",
	"limiter":      "Sound level optimizer",
	"audio_mode":   "Audio profile",
	"sound_effect": "Call sound",
	"mic_effect":   "Call voice",
	"mic_gain":     "Mic gain",
	"chat_opt":     "Chat optimizer",
	"smart_talk":   "Smart Talk",
	"voice_prompt": "Voice prompts",
	"auto_off":     "Auto power off",
}

var tuiGroups = []struct {
	title string
	keys  []string
}{
	{"Status", []string{"battery", "source"}},
	{"Noise control", []string{"mode", "anc_level", "amb_level", "anc_adapt", "auto_comp", "balance"}},
	{"Audio", []string{"hires", "audio3d", "eq_bass", "safesound", "limiter", "audio_mode", "sound_effect"}},
	{"Microphone & calls", []string{"mic_effect", "mic_gain", "chat_opt", "smart_talk"}},
	{"System", []string{wearKey, "voice_prompt", "auto_off"}},
}

func buildTUIRows() []tuiRow {
	var rows []tuiRow
	for _, group := range tuiGroups {
		rows = append(rows, tuiRow{header: true, title: group.title})
		for _, key := range group.keys {
			label := tuiSettingLabels[key]
			if label == "" {
				label = key
			}
			rows = append(rows, tuiRow{key: key, label: label})
		}
	}
	return rows
}

func (m tuiModel) View() string {
	if m.width == 0 || m.height == 0 {
		return styleMuted.Render("Loading…")
	}
	if m.width < 50 || m.height < 20 {
		msg := styleWarning.Render("Terminal too small") + "\n" + styleMuted.Render("resize to at least 50x20")
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
	}
	if m.overlay != overlayNone {
		return m.renderOverlay()
	}
	return m.renderMain()
}

func (m tuiModel) renderMain() string {
	lines := []string{
		m.renderHeader(),
		"",
		m.renderList(),
		m.renderStatusLine(),
		m.renderFooter(),
	}
	return strings.Join(lines, "\n")
}

func (m tuiModel) renderHeader() string {
	left := styleTitle.Render("n9ctrl")
	if m.width >= 60 {
		left += "  " + styleMuted.Render(deviceName)
	}

	right := connectionIndicator("dongle", m.state.Dongle) + "  " + connectionIndicator("headset", m.state.Headset)
	if m.busy || !m.state.Headset || !m.state.RecLoaded {
		right = m.spinner.View() + " " + right
	}

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	gap = max(gap, 1)
	return left + strings.Repeat(" ", gap) + right
}

func connectionIndicator(label string, connected bool) string {
	if connected {
		return styleSuccess.Render("●") + " " + styleMuted.Render(label)
	}
	return styleError.Render("○") + " " + styleMuted.Render(label)
}

func (m tuiModel) renderList() string {
	height := m.listHeight()
	if len(m.rows) == 0 {
		return styleMuted.Render("No settings")
	}

	start := m.offset
	start = max(start, 0)
	start = min(start, len(m.rows))
	end := min(len(m.rows), start+height)

	lines := make([]string, 0, height)
	for i := start; i < end; i++ {
		lines = append(lines, m.renderRow(i))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (m tuiModel) renderRow(index int) string {
	row := m.rows[index]
	if row.header {
		return styleGroup.Render(" " + row.title)
	}

	value, available := m.valueFor(row.key)
	labelWidth := m.labelWidth()

	if index == m.cursor {
		raw := fmt.Sprintf("▸ %-*s  %s", labelWidth, row.label, value)
		if pad := m.width - lipgloss.Width(raw); pad > 0 {
			raw += strings.Repeat(" ", pad)
		}
		return styleSelected.Render(raw)
	}

	line := "  " + fmt.Sprintf("%-*s", labelWidth, row.label) + "  " + m.styledValue(row.key, value, available)
	if def, ok := knownSetting(row.key); ok && def.readOnly {
		line += styleMuted.Render("  ro")
	}
	return line
}

func (m tuiModel) labelWidth() int {
	width := 28
	if m.width < 70 {
		width = 22
	}
	if width < 10 {
		width = 10
	}
	return width
}

func (m tuiModel) valueFor(key string) (string, bool) {
	switch key {
	case wearKey:
		return m.wear.label(), true
	case "battery":
		if m.state.Battery == nil {
			return "—", false
		}
		return formatTUIBattery(m.state.Battery), true
	case "mode":
		if m.state.Mode == nil {
			return "—", false
		}
		return *m.state.Mode, true
	case "source":
		v, ok := m.state.Rec["source"]
		if !ok {
			return "—", false
		}
		n, ok := numericValue(v)
		if !ok {
			return fmt.Sprintf("%v", v), true
		}
		return formatSource(n), true
	default:
		v, ok := m.state.Rec[key]
		if !ok {
			return "—", false
		}
		out, ok := formatSettingValue(key, v)
		return out, ok
	}
}

func (m tuiModel) styledValue(key, value string, available bool) string {
	if !available {
		return styleMuted.Render("—")
	}

	switch key {
	case wearKey:
		switch value {
		case "on":
			return styleSuccess.Render(value)
		case "off":
			return styleMuted.Render(value)
		default:
			return styleWarning.Render(value)
		}
	case "battery":
		n, _ := strconv.Atoi(strings.TrimSuffix(value, "%"))
		switch {
		case n <= 20:
			return styleError.Render(value)
		case n <= 40:
			return styleWarning.Render(value)
		default:
			return styleSuccess.Render(value)
		}
	case "mode":
		switch value {
		case "anc":
			return styleSuccess.Render(value)
		case "ambient":
			return styleAccent.Render(value)
		default:
			return styleMuted.Render(value)
		}
	case "source":
		return styleAccent.Render(value)
	}

	if def, ok := knownSetting(key); ok && def.kind == settingBool {
		if value == "on" {
			return styleSuccess.Render(value)
		}
		return styleMuted.Render(value)
	}

	if strings.HasPrefix(value, "on ") {
		return styleSuccess.Render("on") + value[2:]
	}
	if strings.HasPrefix(value, "off ") {
		return styleMuted.Render("off") + value[3:]
	}
	return value
}

func (m tuiModel) renderStatusLine() string {
	if m.busy {
		return styleAccent.Render(m.spinner.View() + " " + m.busyLabel)
	}

	if m.status != "" {
		text := truncatePlain(m.status, m.width)
		switch m.statusKind {
		case statusError:
			return styleError.Render(text)
		case statusWarning:
			return styleWarning.Render(text)
		case statusSuccess:
			return styleSuccess.Render(text)
		default:
			return styleAccent.Render(text)
		}
	}

	if row, ok := m.selectedSetting(); ok {
		if row.key == wearKey {
			return styleMuted.Render(truncatePlain(m.wear.hint(), m.width))
		}
		if def, ok := knownSetting(row.key); ok {
			if def.readOnly {
				return styleMuted.Render(truncatePlain(row.label+" is read-only", m.width))
			}
			text := truncatePlain("enter to choose • "+tuiSettingTitle(row.key)+": "+tuiPickerHint(row.key), m.width)
			if rest, ok := strings.CutPrefix(text, "enter"); ok {
				return styleKey.Render("enter") + styleMuted.Render(rest)
			}
			return styleMuted.Render(text)
		}
	}
	if !m.state.Dongle {
		return styleWarning.Render("waiting for USB dongle…")
	}
	if !m.state.Headset {
		return styleWarning.Render("waiting for headset…")
	}
	return ""
}

func (m tuiModel) renderFooter() string {
	return renderHints(m.width, " ",
		tuiHint{"↑/↓", "move"},
		tuiHint{"enter", "choose"},
		tuiHint{"space", "toggle"},
		tuiHint{"?", "help"},
		tuiHint{"q", "quit"},
		tuiHint{"r", "refresh"},
		tuiHint{"e", "export"},
		tuiHint{"i", "import"},
	)
}

func (m tuiModel) renderOverlay() string {
	switch m.overlay {
	case overlayPicker:
		return m.renderPickerOverlay()
	case overlayExport:
		return m.renderExportOverlay()
	case overlayImport:
		return m.renderImportOverlay()
	case overlayImportPreview:
		return m.renderImportPreviewOverlay()
	case overlayConfirmHires:
		return m.renderConfirmHiresOverlay()
	case overlayHelp:
		return m.renderHelpOverlay()
	case overlayResult:
		return m.renderResultOverlay()
	default:
		return m.renderMain()
	}
}

func (m tuiModel) renderPickerOverlay() string {
	p := m.picker
	if len(p.options) == 0 {
		return m.modal("Choose value", styleMuted.Render("No options available."), tuiHint{"esc", "close"})
	}

	contentWidth := m.modalContentWidth()
	height := m.pickerHeight()
	start := p.offset
	start = max(start, 0)
	start = min(start, len(p.options))
	end := min(len(p.options), start+height)

	current, hasCurrent := m.currentValue(p.key)
	lines := make([]string, 0, height)
	for i := start; i < end; i++ {
		option := p.options[i]
		isCurrent := hasCurrent && valEqual(option.value, current)
		marker := " "
		if isCurrent {
			marker = "●"
		}
		prefix := "  "
		if i == p.selected {
			prefix = "▸ "
		}

		raw := prefix + marker + " " + option.label
		if option.detail != "" {
			raw += "  " + option.detail
		}
		raw = truncatePlain(raw, contentWidth)

		if i == p.selected {
			if pad := contentWidth - len([]rune(raw)); pad > 0 {
				raw += strings.Repeat(" ", pad)
			}
			lines = append(lines, styleSelected.Render(raw))
			continue
		}

		markerText := styleMuted.Render(marker)
		if isCurrent {
			markerText = styleSuccess.Render(marker)
		}
		line := prefix + markerText + " " + option.label
		if option.detail != "" {
			line += styleMuted.Render("  " + option.detail)
		}
		lines = append(lines, line)
	}
	for len(lines) < height {
		lines = append(lines, "")
	}

	selected := p.options[p.selected]
	header := styleMuted.Render("CLI key  ") + styleAccent.Render(p.key)
	if p.hint != "" {
		remaining := contentWidth - lipgloss.Width(header) - 5
		if remaining > 0 {
			header += styleMuted.Render("  ·  " + truncatePlain(p.hint, remaining))
		}
	}
	body := header + "\n\n"
	body += strings.Join(lines, "\n")
	body += "\n\n" + styleMuted.Render("selected  ") + styleAccent.Render(truncatePlain(tuiOptionText(selected), contentWidth-12))

	title := fmt.Sprintf("%s  (%d/%d)", p.title, p.selected+1, len(p.options))
	return m.modal(title, body,
		tuiHint{"↑/↓", "pick"},
		tuiHint{"enter", "apply"},
		tuiHint{"esc", "cancel"},
	)
}

func (m tuiModel) renderExportOverlay() string {
	body := styleMuted.Render("Write a JSON backup to:") + "\n\n" + m.input.View()
	if m.inputError != nil {
		body += "\n" + styleError.Render(m.inputError.Error())
	}
	return m.modal("Export settings", body, tuiHint{"enter", "save"}, tuiHint{"esc", "cancel"})
}

func (m tuiModel) renderImportOverlay() string {
	body := styleMuted.Render("Read a JSON backup from:") + "\n\n" + m.input.View()
	if m.inputError != nil {
		body += "\n" + styleError.Render(m.inputError.Error())
	}
	toggle := "[ ]"
	if m.importAllowReboot {
		toggle = "[x]"
	}
	body += "\n\n" + styleMuted.Render("allow Hi-Res reboot  ") + styleAccent.Render(toggle+"  ctrl+r")
	return m.modal("Import settings", body, tuiHint{"enter", "preview"}, tuiHint{"esc", "cancel"})
}

func (m tuiModel) renderImportPreviewOverlay() string {
	reboot := "no"
	if m.importAllowReboot {
		reboot = "yes"
	}
	contentWidth := m.modalContentWidth()
	body := styleMuted.Render(truncatePlain("File  "+m.importPath, contentWidth)) + "\n"
	body += styleMuted.Render("allow reboot  ") + styleAccent.Render(reboot) + "\n\n"
	body += fitLines(scrollText(m.previewText, m.previewScroll, m.previewHeight()), contentWidth)
	return m.modal("Import preview", body,
		tuiHint{"enter/y", "apply"},
		tuiHint{"esc", "cancel"},
		tuiHint{"j/k", "scroll"},
	)
}

func (m tuiModel) renderConfirmHiresOverlay() string {
	body := "Changing Hi-Res audio reboots the headset.\n\n"
	body += styleMuted.Render("new value  ") + styleAccent.Render(formatAny("hires", m.pendingValue))
	return m.modal("Reboot required", body, tuiHint{"y/enter", "apply"}, tuiHint{"n/esc", "cancel"})
}

func (m tuiModel) renderHelpOverlay() string {
	lines := []string{
		styleKey.Render("↑/↓, j/k") + styleMuted.Render("       move"),
		styleKey.Render("pgup/pgdn, g/G") + styleMuted.Render("  jump"),
		styleKey.Render("enter") + styleMuted.Render("           choose value"),
		styleKey.Render("space") + styleMuted.Render("           toggle on/off"),
		styleKey.Render("r") + styleMuted.Render("               refresh"),
		styleKey.Render("e / i") + styleMuted.Render("           export / import"),
		styleKey.Render("? / esc") + styleMuted.Render("         help / close"),
		styleKey.Render("q, ctrl+c") + styleMuted.Render("      quit"),
		"",
		styleMuted.Render("Mode/source are chosen with enter."),
		styleMuted.Render("Filter level needs matching mode."),
		styleMuted.Render("Hi-Res asks before reboot."),
	}
	return m.modal("Help", strings.Join(lines, "\n"), tuiHint{"esc/?", "close"})
}

func (m tuiModel) renderResultOverlay() string {
	body := fitLines(scrollText(m.resultText, m.resultScroll, m.previewHeight()), m.modalContentWidth())
	return m.modal(m.resultTitle, body, tuiHint{"esc/enter", "close"}, tuiHint{"j/k", "scroll"})
}

func (m tuiModel) modal(title, body string, hints ...tuiHint) string {
	width := m.modalWidth()
	contentWidth := max(1, width-4)
	title = truncatePlain(title, contentWidth)
	footer := renderHints(contentWidth, " • ", hints...)
	content := styleTitle.Render(title) + "\n\n" + body + "\n\n" + footer
	box := styleModal.Width(width).Render(content)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func renderHints(width int, separator string, hints ...tuiHint) string {
	if width <= 0 {
		width = 80
	}

	parts := make([]string, 0, len(hints))
	used := 0
	separatorWidth := lipgloss.Width(separator)
	for _, hint := range hints {
		plain := hint.key
		rendered := styleKey.Render(hint.key)
		if hint.desc != "" {
			plain += " " + hint.desc
			rendered += " " + styleMuted.Render(hint.desc)
		}

		addWidth := lipgloss.Width(plain)
		if len(parts) > 0 {
			addWidth += separatorWidth
		}
		if len(parts) > 0 && used+addWidth > width {
			break
		}
		parts = append(parts, rendered)
		used += addWidth
	}
	return strings.Join(parts, styleMuted.Render(separator))
}

func (m tuiModel) modalWidth() int {
	return min(72, max(30, m.width-10))
}

func (m tuiModel) modalContentWidth() int {
	return max(1, m.modalWidth()-4)
}

func truncatePlain(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "…"
}

func fitLines(text string, width int) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = truncatePlain(line, width)
	}
	return strings.Join(lines, "\n")
}
