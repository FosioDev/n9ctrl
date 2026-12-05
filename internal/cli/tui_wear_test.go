package cli

import (
	"strings"
	"testing"
)

func TestWearControlWorksWithoutHeadset(t *testing.T) {
	m := newTUIModel(nil)
	for i, row := range m.rows {
		if row.key == wearKey {
			m.cursor = i
			break
		}
	}
	m.wear = wearStatus{load: "loaded", active: "active", unit: "enabled"}
	m, _ = m.startPicker()
	if m.overlay != overlayPicker || m.picker.options[m.picker.selected].value != true {
		t.Fatal("expected On to be selected")
	}
	m, cmd := m.applyPicker()
	if cmd != nil {
		t.Fatal("selecting current value issued a command")
	}
	m, cmd = m.toggleSelected()
	if cmd == nil || !m.busy {
		t.Fatal("Space should start an asynchronous service change")
	}
	off := wearStatus{load: "loaded", active: "inactive", unit: "disabled"}
	m, _ = m.update(wearStatusMsg{version: m.wearVersion, changed: true, status: off})
	m, _ = m.update(wearStatusMsg{version: m.wearVersion - 1, status: wearStatus{}})
	if m.busy || m.wear.label() != "off" {
		t.Fatal("stale read overwrote the new state")
	}
	m.wear = wearStatus{load: "not-found"}
	m, cmd = m.startPicker()
	if m.overlay != overlayNone || cmd != nil || !strings.Contains(m.status, "Install") {
		t.Fatal("a missing service should show installation instructions")
	}
}
