package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const wearKey = "auto-pause"

type wearStatus struct {
	load, active, unit string
	problem            string
}

func (s wearStatus) ready() bool    { return s.load == "loaded" && s.problem == "" }
func (s wearStatus) switchOn() bool { return s.active == "active" || s.unit == "enabled" }

func (s wearStatus) label() string {
	switch {
	case s.load == "not-found":
		return "unit not installed"
	case s.problem != "":
		return "unavailable"
	case s.load == "":
		return "checking…"
	case !s.ready():
		return s.load
	case s.active == "active" && s.unit == "enabled":
		return "on"
	case s.active == "inactive" && s.unit == "disabled":
		return "off"
	default:
		return s.active + " (" + s.unit + ")"
	}
}

func (s wearStatus) hint() string {
	switch {
	case s.load == "not-found":
		return "Install desktop/n9ctrl-wear.service as described in README → Auto-pause."
	case s.problem != "":
		return s.problem
	case !s.ready():
		return "Auto-pause service: " + s.label()
	default:
		return "Space to toggle • Enter to choose • Pause on removal, resume on wear"
	}
}

type wearStatusMsg struct {
	version uint64
	status  wearStatus
	changed bool
	err     error
}

func readWearStatus() wearStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// systemctl can return a nonzero exit code with LoadState=not-found.
	output, err := wearSystemctl(ctx, "show", wearProperties, wearUnit).Output()
	var s wearStatus
	for line := range strings.SplitSeq(string(output), "\n") {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "LoadState":
			s.load = value
		case "ActiveState":
			s.active = value
		case "UnitFileState":
			s.unit = value
		}
	}
	if err != nil && s.load != "not-found" {
		s.problem = fmt.Sprintf("Cannot read the systemd user service: %v", err)
	}
	return s
}

func readWearCmd(version uint64) tea.Cmd {
	return func() tea.Msg { return wearStatusMsg{version: version, status: readWearStatus()} }
}

func changeWearCmd(version uint64, on bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		output, err := wearSystemctl(ctx, wearSwitchArgs(on)...).CombinedOutput()
		if err != nil {
			err = fmt.Errorf("Auto-pause: %w %s", err, strings.TrimSpace(string(output)))
		}
		return wearStatusMsg{version: version, changed: true, status: readWearStatus(), err: err}
	}
}
