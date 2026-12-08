package tui

import (
	"strings"
	"testing"
)

func TestRemoteHeaderSurvivesANarrowTerminal(t *testing.T) {
	m := NewModel(Config{RemoteHost: "linux-dev"})
	m.width, m.height = 20, 4
	if !strings.Contains(m.screenBody(), "linux-dev remote") {
		t.Fatalf("narrow body lost the host: %q", m.screenBody())
	}
	m.width, m.height = 48, 12
	if !strings.Contains(m.screenBody(), "linux-dev") || !strings.Contains(m.screenBody(), "remote") {
		t.Fatalf("table body lost the host: %q", m.screenBody())
	}
}
