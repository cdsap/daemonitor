package tui

import tea "charm.land/bubbletea/v2"

// View renders the monitor.
func (m Model) View() tea.View {
	v := tea.NewView(m.screenBody())
	v.AltScreen = true
	return v
}

func (m Model) screenBody() string {
	if m.width < 40 || m.height < 8 {
		body := "Terminal too small.\nPlease enlarge the window."
		if m.remoteHost != "" {
			return m.remoteHost + " remote\n" + body
		}
		return body
	}
	if m.detailsOpen {
		return m.renderDetails()
	}
	return m.renderTable()
}
