package tui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/charmbracelet/x/ansi"
)

type timelineLoadedMsg struct {
	result model.Timeline
	err    error
}

func (m Model) fetchTimeline() tea.Cmd {
	c := m.client
	until := m.now().UnixMilli()
	q := m.timelineFilters
	window := m.timelineWindow
	if window == 0 {
		window = 30 * time.Minute
	}
	q.SchemaVersion = 1
	q.SinceMs = until - window.Milliseconds()
	q.UntilMs = until
	if q.Limit == 0 {
		q.Limit = model.TimelineMaxRecords
	}
	return func() tea.Msg {
		if c == nil {
			return timelineLoadedMsg{err: fmt.Errorf("no client")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if q.HostID == "" {
			h, err := c.Health(ctx)
			if err != nil {
				return timelineLoadedMsg{err: err}
			}
			q.HostID = h.HostID
		}
		result, err := c.Timeline(ctx, q)
		return timelineLoadedMsg{result: result, err: err}
	}
}

func (m Model) renderTimeline() string {
	lines := []string{"PROCESS LIFECYCLE · r refresh · esc back", "Unix ms · intervals unknown · disappearance detection is not exit"}
	if m.timeline.SchemaVersion == 1 {
		lines = append(lines, fmt.Sprintf("Host %s · window %d–%d · role %s · ecosystem %s", m.timeline.Query.HostID, m.timeline.Query.SinceMs, m.timeline.Query.UntilMs, m.timeline.Query.Role, m.timeline.Query.Ecosystem))
	}
	if m.timelineLoading {
		lines = append(lines, "Loading...")
	} else if m.timelineError != "" {
		lines = append(lines, "Timeline unavailable: "+m.timelineError)
	} else if len(m.timeline.Lanes) == 0 {
		lines = append(lines, "No observed process incarnations in this window.")
	}
	for _, l := range m.timeline.Lanes {
		lines = append(lines, fmt.Sprintf("%s | %s | %s (%s)", l.InstanceID, l.Role, l.State, l.Ecosystem), fmt.Sprintf("  OS created %d · first observed %d · last observed %d", l.CreateTimeMs, l.FirstObservedMs, l.LastObservedMs))
		if l.DisappearanceDetectedMs != nil {
			lines = append(lines, fmt.Sprintf("  disappearance detected %d", *l.DisappearanceDetectedMs))
		}
		for _, r := range l.Relationships {
			lines = append(lines, fmt.Sprintf("  session %s · %s", r.SessionID, r.Association))
		}
		for _, e := range l.Events {
			lines = append(lines, fmt.Sprintf("  %d %s", e.TimestampMs, e.EventType))
		}
	}
	start := min(m.timelineOffset, max(0, len(lines)-m.height))
	end := min(len(lines), start+m.height)
	for i := start; i < end; i++ {
		// Stored IDs and remote error messages cannot inject terminal control sequences.
		lines[i] = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, ansi.Strip(lines[i]))
		lines[i] = ansi.Truncate(lines[i], m.width, "")
	}
	return strings.Join(lines[start:end], "\n")
}
