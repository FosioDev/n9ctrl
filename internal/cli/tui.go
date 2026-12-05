package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/fosiodev/n9ctrl/internal/core"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

type tuiOverlay int

const (
	overlayNone tuiOverlay = iota
	overlayPicker
	overlayExport
	overlayImport
	overlayImportPreview
	overlayConfirmHires
	overlayHelp
	overlayResult
)

type tuiStatusKind int

const (
	statusInfo tuiStatusKind = iota
	statusSuccess
	statusWarning
	statusError
)

type tuiTickMsg time.Time

type tuiActionResultMsg struct {
	text    string
	detail  string
	warning bool
	err     error
	refresh bool
}

type tuiImportPreviewMsg struct {
	path        string
	backup      Backup
	targetMode  string
	allowReboot bool
	preview     string
	err         error
}

type tuiModel struct {
	dev   *core.N9
	state core.State

	width  int
	height int

	rows   []tuiRow
	cursor int
	offset int

	overlay    tuiOverlay
	input      textinput.Model
	inputError error
	picker     tuiPicker

	pendingKey   string
	pendingValue any

	importPath        string
	importAllowReboot bool
	importBackup      Backup
	importTargetMode  string
	previewText       string
	previewScroll     int

	resultTitle  string
	resultText   string
	resultScroll int

	busy      bool
	busyLabel string
	spinner   spinner.Model

	wear        wearStatus
	wearReadAt  time.Time
	wearVersion uint64

	status     string
	statusKind tuiStatusKind
	statusAt   time.Time
}

func runTUI(cmd *cobra.Command) error {
	if !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stdout.Fd()) {
		return runStatus(cmd, false)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	dev := core.New(nil, logger)
	defer dev.Close()
	dev.SetWindowOpen(true)

	model := newTUIModel(dev)
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithContext(cmd.Context()))
	_, err := program.Run()
	if errors.Is(err, tea.ErrProgramKilled) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func newTUIModel(dev *core.N9) tuiModel {
	input := textinput.New()
	input.Prompt = "> "
	input.CharLimit = 256
	input.PromptStyle = styleAccent
	input.PlaceholderStyle = styleMuted
	input.Cursor.Style = styleCursor

	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(styleAccent))

	state := core.State{Rec: map[string]any{}}
	if dev != nil {
		state = dev.State()
	}

	m := tuiModel{
		dev:     dev,
		state:   state,
		rows:    buildTUIRows(),
		input:   input,
		spinner: sp,
	}
	m.cursor = m.firstSelectable()
	return m
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, tuiTick(), readWearCmd(m.wearVersion))
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.update(msg)
	return updated, cmd
}

func (m tuiModel) update(msg tea.Msg) (tuiModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeInput()
		m.clampOffset()
		m.clampPickerOffset()
		return m, nil

	case wearStatusMsg:
		if msg.version == m.wearVersion {
			m.wear = msg.status
			m.wearReadAt = time.Now()
			if msg.changed {
				m.busy = false
				if msg.err != nil {
					m.setStatus(msg.err.Error(), statusError)
				} else {
					m.setStatus("Auto-pause and resume: "+m.wear.label(), statusInfo)
				}
			}
		}
		return m, nil

	case tuiTickMsg:
		prev := m.state
		if m.status != "" {
			ttl := 5 * time.Second
			if m.statusKind == statusError {
				ttl = 10 * time.Second
			}
			if time.Since(m.statusAt) > ttl {
				m.status = ""
			}
		}
		m.state = m.currentState()
		m.noteStateChange(prev)
		m.clampOffset()
		if !m.busy && !m.wearReadAt.IsZero() && time.Since(m.wearReadAt) >= 5*time.Second {
			m.wearReadAt = time.Time{}
			return m, tea.Batch(tuiTick(), readWearCmd(m.wearVersion))
		}
		return m, tuiTick()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tuiActionResultMsg:
		m.busy = false
		if msg.err != nil {
			m.setStatus(msg.err.Error(), statusError)
			if msg.detail != "" {
				m.openResult("Operation failed", msg.detail)
			}
		} else {
			kind := statusSuccess
			if msg.warning {
				kind = statusWarning
			}
			if msg.text != "" {
				m.setStatus(msg.text, kind)
			}
			if msg.detail != "" {
				m.openResult("Result", msg.detail)
			}
		}
		if msg.refresh {
			m.state = m.currentState()
		}
		return m, nil

	case tuiImportPreviewMsg:
		m.busy = false
		if msg.err != nil {
			m.setStatus("Import preview: "+msg.err.Error(), statusError)
			return m, nil
		}
		m.importPath = msg.path
		m.importBackup = msg.backup
		m.importTargetMode = msg.targetMode
		m.importAllowReboot = msg.allowReboot
		m.previewText = msg.preview
		m.previewScroll = 0
		m.overlay = overlayImportPreview
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m tuiModel) handleKey(msg tea.KeyMsg) (tuiModel, tea.Cmd) {
	key := msg.String()

	switch m.overlay {
	case overlayPicker:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "enter":
			return m.applyPicker()
		case "up", "k", "left", "h":
			m.movePicker(-1)
		case "down", "j", "right", "l":
			m.movePicker(1)
		case "pgup":
			m.movePicker(-10)
		case "pgdown":
			m.movePicker(10)
		case "home", "g":
			m.movePickerTo(0)
		case "end", "G":
			m.movePickerTo(len(m.picker.options) - 1)
		}
		return m, nil

	case overlayExport, overlayImport:
		switch key {
		case "esc":
			m.overlay = overlayNone
			m.input.Blur()
			return m, nil
		case "enter":
			if m.overlay == overlayExport {
				return m.submitExport()
			}
			return m.submitImport()
		case "ctrl+r":
			if m.overlay == overlayImport {
				m.importAllowReboot = !m.importAllowReboot
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd

	case overlayImportPreview:
		switch key {
		case "esc", "n":
			m.overlay = overlayNone
		case "y", "enter":
			return m.applyImport()
		case "up", "k":
			m.scrollPreview(-1)
		case "down", "j":
			m.scrollPreview(1)
		case "pgup":
			m.scrollPreview(-10)
		case "pgdown":
			m.scrollPreview(10)
		}
		return m, nil

	case overlayConfirmHires:
		switch key {
		case "y", "enter":
			return m.applyPendingHires()
		case "n", "esc":
			m.overlay = overlayNone
			m.pendingKey = ""
			m.pendingValue = nil
		}
		return m, nil

	case overlayHelp:
		switch key {
		case "esc", "?":
			m.overlay = overlayNone
		case "q", "ctrl+c":
			return m, tea.Quit
		}
		return m, nil

	case overlayResult:
		switch key {
		case "esc", "enter", "q":
			m.overlay = overlayNone
		case "up", "k":
			m.scrollResult(-1)
		case "down", "j":
			m.scrollResult(1)
		case "pgup":
			m.scrollResult(-10)
		case "pgdown":
			m.scrollResult(10)
		}
		return m, nil
	}

	if key == "ctrl+c" || key == "q" {
		return m, tea.Quit
	}
	if key == "?" {
		m.overlay = overlayHelp
		return m, nil
	}
	if m.busy {
		return m, nil
	}

	switch key {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-10)
	case "pgdown":
		m.moveCursor(10)
	case "home", "g":
		m.moveCursorToFirst()
	case "end", "G":
		m.moveCursorToLast()
	case "enter":
		return m.startPicker()
	case " ", "space":
		return m.toggleSelected()
	case "r":
		if !m.state.Headset {
			m.dev.Wake()
			m.setStatus("Waiting for headset…", statusWarning)
			return m, nil
		}
		m.busy = true
		m.busyLabel = "Refreshing…"
		return m, refreshTUICmd(m.dev)
	case "e":
		return m.startExport()
	case "i":
		return m.startImport()
	}
	return m, nil
}

func (m tuiModel) startPicker() (tuiModel, tea.Cmd) {
	row, ok := m.selectedSetting()
	if !ok {
		return m, nil
	}
	def, ok := knownSetting(row.key)
	if row.key == wearKey && !m.wear.ready() {
		m.setStatus(m.wear.hint(), statusWarning)
		return m, nil
	}
	if !ok && row.key != wearKey {
		return m, nil
	}
	if def.readOnly {
		m.setStatus(row.label+" is read-only", statusWarning)
		return m, nil
	}
	if row.key == "anc_level" || row.key == "amb_level" {
		wantMode := "anc"
		label := "ANC"
		if row.key == "amb_level" {
			wantMode = "ambient"
			label = "Ambient"
		}
		curMode := ""
		if m.state.Mode != nil {
			curMode = *m.state.Mode
		}
		if curMode != wantMode {
			m.setStatus(fmt.Sprintf("%s level can only be changed in %s mode", label, label), statusWarning)
			return m, nil
		}
	}

	options := tuiOptionsFor(row.key, m.state)
	if len(options) == 0 {
		m.setStatus("No selectable values for "+row.label, statusWarning)
		return m, nil
	}

	selected := 0
	if current, ok := m.currentValue(row.key); ok {
		found := -1
		for i, option := range options {
			if valEqual(option.value, current) {
				found = i
				break
			}
		}
		if found < 0 {
			options = append([]tuiPickerOption{{
				label:  formatAny(row.key, current),
				detail: "current value",
				value:  current,
			}}, options...)
			found = 0
		}
		selected = found
	}

	m.picker = tuiPicker{
		key:      row.key,
		title:    "Choose " + tuiSettingTitle(row.key),
		hint:     tuiPickerHint(row.key),
		options:  options,
		selected: selected,
		offset:   max(0, selected-m.pickerHeight()/2),
	}
	m.clampPickerOffset()
	m.overlay = overlayPicker
	return m, nil
}

func (m tuiModel) applyPicker() (tuiModel, tea.Cmd) {
	if len(m.picker.options) == 0 {
		m.overlay = overlayNone
		return m, nil
	}
	option := m.picker.options[m.picker.selected]
	if current, ok := m.currentValue(m.picker.key); ok && valEqual(option.value, current) {
		m.overlay = overlayNone
		label := tuiSettingLabels[m.picker.key]
		if label == "" {
			label = m.picker.key
		}
		m.setStatus(label+" is already "+tuiOptionText(option), statusInfo)
		return m, nil
	}
	return m.beginApply(m.picker.key, option.value)
}

func (m *tuiModel) movePicker(delta int) {
	m.movePickerTo(m.picker.selected + delta)
}

func (m *tuiModel) movePickerTo(index int) {
	if len(m.picker.options) == 0 {
		return
	}
	m.picker.selected = min(max(0, index), len(m.picker.options)-1)
	m.clampPickerOffset()
}

func (m *tuiModel) clampPickerOffset() {
	if len(m.picker.options) == 0 {
		m.picker.offset = 0
		return
	}
	height := m.pickerHeight()
	if m.picker.selected < m.picker.offset {
		m.picker.offset = m.picker.selected
	}
	if m.picker.selected >= m.picker.offset+height {
		m.picker.offset = m.picker.selected - height + 1
	}
	maxOffset := max(0, len(m.picker.options)-height)
	m.picker.offset = min(max(0, m.picker.offset), maxOffset)
}

func (m tuiModel) pickerHeight() int {
	return max(4, min(12, m.height-12))
}

func (m tuiModel) toggleSelected() (tuiModel, tea.Cmd) {
	row, ok := m.selectedSetting()
	if !ok {
		return m, nil
	}
	if row.key == wearKey {
		if !m.wear.ready() {
			m.setStatus(m.wear.hint(), statusWarning)
			return m, nil
		}
		return m.beginApply(wearKey, !m.wear.switchOn())
	}
	def, ok := knownSetting(row.key)
	if !ok {
		return m, nil
	}
	if def.readOnly {
		m.setStatus(row.label+" is read-only", statusWarning)
		return m, nil
	}
	if def.kind != settingBool {
		m.setStatus("Use enter to choose "+row.label, statusInfo)
		return m, nil
	}

	cur, ok := m.state.Rec[row.key]
	if !ok {
		m.setStatus(row.label+" is not loaded yet", statusWarning)
		return m, nil
	}
	current, _ := numericValue(cur)
	next := 1
	if current != 0 {
		next = 0
	}
	return m.beginApply(row.key, next)
}

func (m tuiModel) beginApply(key string, value any) (tuiModel, tea.Cmd) {
	if key == wearKey {
		m.overlay = overlayNone
		m.busy = true
		m.busyLabel = "Updating auto-pause…"
		m.wearVersion++
		return m, changeWearCmd(m.wearVersion, value.(bool))
	}
	if key == "hires" {
		if cur, ok := m.state.Rec[key]; ok && valEqual(cur, value) {
			m.overlay = overlayNone
			m.input.Blur()
			m.setStatus("hires is already "+onOffValue(mustInt(value)), statusInfo)
			return m, nil
		}
		m.pendingKey = key
		m.pendingValue = value
		m.overlay = overlayConfirmHires
		m.input.Blur()
		return m, nil
	}
	return m.startApply(key, value)
}

func (m tuiModel) startApply(key string, value any) (tuiModel, tea.Cmd) {
	m.overlay = overlayNone
	m.input.Blur()
	m.busy = true
	m.busyLabel = "Applying " + key + "…"
	return m, applySettingCmd(m.dev, key, value)
}

func (m tuiModel) applyPendingHires() (tuiModel, tea.Cmd) {
	if m.pendingKey == "" {
		m.overlay = overlayNone
		return m, nil
	}
	key, value := m.pendingKey, m.pendingValue
	m.pendingKey = ""
	m.pendingValue = nil
	return m.startApply(key, value)
}

func (m tuiModel) startExport() (tuiModel, tea.Cmd) {
	m.overlay = overlayExport
	m.input.Reset()
	m.input.Prompt = "file: "
	m.input.Placeholder = "n9ctrl-backup.json"
	m.input.SetValue("n9ctrl-backup-" + time.Now().Format("20060102-150405") + ".json")
	m.input.CursorEnd()
	m.inputError = nil
	m.resizeInput()
	return m, m.input.Focus()
}

func (m tuiModel) submitExport() (tuiModel, tea.Cmd) {
	path := strings.TrimSpace(m.input.Value())
	if path == "" {
		m.inputError = errors.New("file path is required")
		return m, nil
	}
	m.overlay = overlayNone
	m.input.Blur()
	m.busy = true
	m.busyLabel = "Exporting…"
	return m, exportBackupCmd(path, m.state)
}

func (m tuiModel) startImport() (tuiModel, tea.Cmd) {
	m.overlay = overlayImport
	m.input.Reset()
	m.input.Prompt = "file: "
	m.input.Placeholder = "n9ctrl-backup.json"
	m.inputError = nil
	m.importAllowReboot = false
	m.resizeInput()
	return m, m.input.Focus()
}

func (m tuiModel) submitImport() (tuiModel, tea.Cmd) {
	path := strings.TrimSpace(m.input.Value())
	if path == "" {
		m.inputError = errors.New("file path is required")
		return m, nil
	}
	m.overlay = overlayNone
	m.input.Blur()
	m.busy = true
	m.busyLabel = "Loading backup…"
	return m, importPreviewTUICmd(m.dev, path, m.importAllowReboot)
}

func (m tuiModel) applyImport() (tuiModel, tea.Cmd) {
	if m.importPath == "" {
		m.overlay = overlayNone
		return m, nil
	}
	m.overlay = overlayNone
	m.busy = true
	m.busyLabel = "Importing…"
	return m, applyImportTUICmd(m.dev, m.importBackup, m.importTargetMode, m.importAllowReboot)
}

func (m tuiModel) currentState() core.State {
	if m.dev == nil {
		return m.state
	}
	return m.dev.State()
}

func (m *tuiModel) noteStateChange(prev core.State) {
	switch {
	case !prev.Dongle && m.state.Dongle:
		m.setStatus("Dongle connected", statusSuccess)
	case prev.Dongle && !m.state.Dongle:
		m.setStatus("Dongle disconnected", statusError)
	case !prev.Headset && m.state.Headset:
		m.setStatus("Headset connected", statusSuccess)
	case prev.Headset && !m.state.Headset:
		m.setStatus("Headset disconnected", statusError)
	case !prev.RecLoaded && m.state.RecLoaded:
		m.setStatus("Settings loaded", statusSuccess)
	}
}

func (m *tuiModel) setStatus(text string, kind tuiStatusKind) {
	m.status = text
	m.statusKind = kind
	m.statusAt = time.Now()
}

func (m *tuiModel) openResult(title, text string) {
	m.overlay = overlayResult
	m.resultTitle = title
	m.resultText = text
	m.resultScroll = 0
}

func (m *tuiModel) resizeInput() {
	width := m.modalContentWidth()
	width = max(width, 10)
	m.input.Width = width
}

func (m tuiModel) listHeight() int {
	return max(1, m.height-4)
}

func (m *tuiModel) clampOffset() {
	height := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+height {
		m.offset = m.cursor - height + 1
	}
	maxOffset := max(0, len(m.rows)-height)
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m tuiModel) firstSelectable() int {
	for i := range m.rows {
		if !m.rows[i].header {
			return i
		}
	}
	return 0
}

func (m *tuiModel) moveCursor(delta int) {
	idx := m.cursor
	for {
		idx += delta
		if idx < 0 || idx >= len(m.rows) {
			return
		}
		if !m.rows[idx].header {
			m.cursor = idx
			m.clampOffset()
			return
		}
	}
}

func (m *tuiModel) moveCursorToFirst() {
	for i := range m.rows {
		if !m.rows[i].header {
			m.cursor = i
			m.clampOffset()
			return
		}
	}
}

func (m *tuiModel) moveCursorToLast() {
	for i := range slices.Backward(m.rows) {
		if !m.rows[i].header {
			m.cursor = i
			m.clampOffset()
			return
		}
	}
}

func (m tuiModel) selectedSetting() (tuiRow, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return tuiRow{}, false
	}
	row := m.rows[m.cursor]
	if row.header {
		return tuiRow{}, false
	}
	return row, true
}

func (m *tuiModel) scrollPreview(delta int) {
	lines := len(strings.Split(m.previewText, "\n"))
	maxOffset := max(0, lines-m.previewHeight())
	m.previewScroll = min(max(0, m.previewScroll+delta), maxOffset)
}

func (m *tuiModel) scrollResult(delta int) {
	lines := len(strings.Split(m.resultText, "\n"))
	maxOffset := max(0, lines-m.previewHeight())
	m.resultScroll = min(max(0, m.resultScroll+delta), maxOffset)
}

func (m tuiModel) previewHeight() int {
	return max(5, m.height-18)
}

func tuiTick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg {
		return tuiTickMsg(t)
	})
}

func applySettingCmd(dev *core.N9, key string, value any) tea.Cmd {
	return func() tea.Msg {
		if key == "mode" {
			mode, _ := value.(string)
			ok, err := dev.SetMode(mode)
			if err != nil {
				return tuiActionResultMsg{err: err}
			}
			if !ok {
				return tuiActionResultMsg{err: fmt.Errorf("headset did not confirm mode change to %s", mode)}
			}
			dev.Wake()
			return tuiActionResultMsg{text: "mode = " + mode, refresh: true}
		}

		ok, err := dev.SetResource(key, value)
		if err != nil {
			return tuiActionResultMsg{err: fmt.Errorf("set %s: %w", key, err)}
		}
		if !ok {
			return tuiActionResultMsg{err: fmt.Errorf("headset did not confirm setting %s", key)}
		}
		dev.Wake()

		msg := tuiActionResultMsg{refresh: true}
		switch key {
		case "source":
			n, _ := numericValue(value)
			msg.text = "source = " + formatSource(n)
			if n == 0 {
				msg.warning = true
				msg.text += " (Bluetooth can drop the dongle link)"
			}
		case "hires":
			msg.text = "hires = " + formatAny(key, value) + "; the headset will restart"
			msg.warning = true
		default:
			msg.text = key + " = " + formatAny(key, value)
		}
		return msg
	}
}

func refreshTUICmd(dev *core.N9) tea.Cmd {
	return func() tea.Msg {
		dev.Update(true)
		dev.ReadResources()
		dev.Wake()
		return tuiActionResultMsg{text: "Refreshed", refresh: true}
	}
}

func exportBackupCmd(path string, st core.State) tea.Cmd {
	return func() tea.Msg {
		data, err := backupJSON(st)
		if err != nil {
			return tuiActionResultMsg{err: err}
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return tuiActionResultMsg{err: err}
		}
		return tuiActionResultMsg{text: "Exported settings to " + path}
	}
}

func importPreviewTUICmd(dev *core.N9, path string, allowReboot bool) tea.Cmd {
	return func() tea.Msg {
		b, targetMode, err := loadBackup(path)
		if err != nil {
			return tuiImportPreviewMsg{err: err}
		}

		var buf bytes.Buffer
		if err := applyBackup(context.Background(), dev, b, targetMode, true, allowReboot, &buf, &buf); err != nil {
			return tuiImportPreviewMsg{err: err}
		}
		preview := strings.TrimSpace(buf.String())
		if preview == "" {
			preview = "No changes: backup already matches current settings."
		}
		preview = strings.ReplaceAll(preview, "use --allow-reboot", "enable allow-reboot with ctrl+r")
		return tuiImportPreviewMsg{
			path:        path,
			backup:      b,
			targetMode:  targetMode,
			allowReboot: allowReboot,
			preview:     preview,
		}
	}
}

func applyImportTUICmd(dev *core.N9, b Backup, targetMode string, allowReboot bool) tea.Cmd {
	return func() tea.Msg {
		var buf bytes.Buffer
		err := applyBackup(context.Background(), dev, b, targetMode, false, allowReboot, &buf, &buf)
		detail := strings.TrimSpace(buf.String())
		detail = strings.ReplaceAll(detail, "use --allow-reboot", "enable allow-reboot with ctrl+r")
		if err != nil {
			return tuiActionResultMsg{err: err, detail: detail}
		}
		dev.Wake()
		return tuiActionResultMsg{text: "Import complete", detail: detail, refresh: true}
	}
}

func scrollText(text string, offset, height int) string {
	lines := strings.Split(text, "\n")
	maxOffset := max(0, len(lines)-height)
	offset = min(max(0, offset), maxOffset)
	end := min(len(lines), offset+height)
	return strings.Join(lines[offset:end], "\n")
}

func formatTUIBattery(v *int) string {
	if v == nil {
		return "—"
	}
	return strconv.Itoa(*v) + "%"
}
