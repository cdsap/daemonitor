package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/logs"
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

func TestTransportErrorKeepsTheOpenSession(t *testing.T) {
	c := client.New("forwarded.sock")
	c.HTTP = &http.Client{Transport: unavailablePeer{}}
	if err := c.Bind(model.Health{HostID: "host", CoreInstanceID: "instance", StorageID: "storage"}, ""); err != nil {
		t.Fatal(err)
	}
	m := NewModel(Config{Client: c, NoColor: true})
	m.width, m.height = 80, 24
	m.processes = []model.Process{{PID: 42, StartTimeMs: 100, Name: "worker"}}
	m.selectedPID = 42
	m.detailsOpen = true
	m.detailProcess = &m.processes[0]
	m.detailTail = &logs.Tail{}
	if _, err := c.Processes(context.Background()); err == nil || errors.Is(err, client.ErrIdentityChanged) {
		t.Fatalf("transport err=%v", err)
	}
	if c.IdentityInvalidated() {
		t.Fatal("transport error latched the binding")
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next := updated.(Model)
	if len(next.processes) != 1 || next.selectedPID != 42 || !next.detailsOpen || next.detailTail == nil {
		t.Fatal("transport error cleared the session")
	}
	if strings.Contains(next.lastError, "reconnect required") {
		t.Fatalf("status=%q", next.lastError)
	}
}

type replacedPeer struct{}

func (replacedPeer) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"host_id":"host","core_instance_id":"other","storage_id":"storage"}`
	if r.URL.Path != "/v1/health" {
		body = `{"processes":[{"pid":99}]}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestIdentityChangeClearsCachedStateAndStillAllowsQuit(t *testing.T) {
	c := client.New("forwarded.sock")
	c.HTTP = &http.Client{Transport: replacedPeer{}}
	if err := c.Bind(model.Health{HostID: "host", CoreInstanceID: "instance", StorageID: "storage"}, ""); err != nil {
		t.Fatal(err)
	}
	m := NewModel(Config{Client: c})
	m.processes = []model.Process{{PID: 42, StartTimeMs: 100}}
	m.selectedPID = 42
	m.detailsOpen = true
	m.detailTail = &logs.Tail{}
	if _, err := c.Processes(context.Background()); !errors.Is(err, client.ErrIdentityChanged) {
		t.Fatalf("err=%v", err)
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
