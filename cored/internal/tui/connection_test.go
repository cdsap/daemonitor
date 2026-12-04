package tui

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"fmt"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"net/http"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestUnverifiedConnectionCannotInvokeLocalTerminator(t *testing.T) {
	calls := 0
	m := NewModel(Config{Client: client.New("forwarded-local.sock"), Terminate: func(context.Context, int32, int64) error { calls++; return nil }})
	msg := m.killProcesses(killRequest{targets: []model.Process{{PID: 42, StartTimeMs: 100}}})().(killFinishedMsg)
	if calls != 0 || len(msg.failures) != 1 {
		t.Fatalf("calls=%d failures=%v", calls, msg.failures)
	}
}

type unavailablePeer struct{}

func (unavailablePeer) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("peer changed")
}

func TestInvalidatedConnectionClearsCachedStateAndStillAllowsQuit(t *testing.T) {
	c := client.New("forwarded.sock")
	c.HTTP = &http.Client{Transport: unavailablePeer{}}
	if err := c.Bind(model.Health{HostID: "host", CoreInstanceID: "instance", StorageID: "storage"}, ""); err != nil {
		t.Fatal(err)
	}
	m := NewModel(Config{Client: c})
	m.processes = []model.Process{{PID: 42, StartTimeMs: 100}}
	m.selectedPID = 42
	m.detailsOpen = true
	m.detailTail = &logs.Tail{}
	if _, err := c.Processes(context.Background()); err == nil {
		t.Fatal("expected identity failure")
	}
	updated, _ := m.Update(snapshotLoadedMsg{snap: model.Snapshot{Processes: []model.Process{{PID: 99}}}})
	next := updated.(Model)
	if len(next.processes) != 0 || next.selectedPID != 0 || next.detailsOpen || next.detailTail != nil {
		t.Fatal("stale peer state retained")
	}
	_, cmd := next.Update(tea.KeyPressMsg{Code: 'q'})
	if cmd == nil {
		t.Fatal("invalidated TUI cannot quit")
	}
}
