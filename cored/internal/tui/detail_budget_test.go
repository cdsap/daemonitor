package tui

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

type pacedCore struct {
	mu          sync.Mutex
	delay       time.Duration
	failHistory bool
	requests    int
}

func (s *pacedCore) RoundTrip(r *http.Request) (*http.Response, error) {
	if s.delay > 0 {
		timer := time.NewTimer(s.delay)
		select {
		case <-r.Context().Done():
			timer.Stop()
			return nil, r.Context().Err()
		case <-timer.C:
		}
	}
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
	if s.failHistory && r.URL.Path == "/v1/processes/history" {
		return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("history down")), Request: r}, nil
	}
	body := `{}`
	switch r.URL.Path {
	case "/v1/health":
		body = `{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}`
	case "/v1/builds":
		body = `{"count":0,"builds":[]}`
	case "/v1/processes/history":
		body = `{"processes":[]}`
	case "/v1/diagnostics":
		body = `{"diagnostics":[]}`
	case "/v1/lifecycle":
		body = `{"lanes":[]}`
	case "/v1/daemon-logs":
		body = `{"logs":[]}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func boundDetailModel(t *testing.T, core *pacedCore, kind string) (Model, model.Process) {
	t.Helper()
	c := client.New("ssh:lab")
	c.HTTP = &http.Client{Transport: core, Timeout: 3 * time.Second}
	if err := c.Bind(model.Health{HostID: "host-a", CoreInstanceID: "core-1", StorageID: "store-1"}, ""); err != nil {
		t.Fatal(err)
	}
	p := model.Process{PID: 7, Type: kind, StartTimeMs: 4_102_444_800_000, Name: "worker"}
	m := NewModel(Config{Client: c, RemoteHost: "lab", NoColor: true})
	m.width, m.height = 80, 24
	m.connected = true
	m.processes = []model.Process{p}
	m.selectedPID = int64(p.PID)
	m.detailsOpen, m.detailProcess, m.detailLoading = true, &p, true
	return m, p
}

func TestSlowBoundDetailFetchKeepsDiagnosticsLifecycleAndIdentity(t *testing.T) {
	for _, kind := range []string{"GRADLE_DAEMON", "BAZEL_SERVER"} {
		t.Run(kind, func(t *testing.T) {
			core := &pacedCore{delay: 110 * time.Millisecond}
			m, p := boundDetailModel(t, core, kind)
			loaded := m.fetchDetails(p)().(detailsLoadedMsg)
			if loaded.diagnosticsErr != nil || loaded.lifecycleErr != nil {
				t.Fatalf("diag=%v life=%v", loaded.diagnosticsErr, loaded.lifecycleErr)
			}
			if m.client.IdentityInvalidated() {
				t.Fatal("slow detail read latched the binding")
			}
			updated, _ := m.Update(loaded)
			next := updated.(Model)
			if len(next.processes) != 1 || next.selectedPID != int64(p.PID) || !next.detailsOpen {
				t.Fatalf("detail update cleared the session: processes=%d open=%v pid=%d", len(next.processes), next.detailsOpen, next.selectedPID)
			}
			if strings.Contains(next.lastError, "reconnect required") || strings.Contains(next.View().Content, "reconnect required") {
				t.Fatalf("status=%q\n%s", next.lastError, next.View().Content)
			}
			if _, err := m.client.Health(context.Background()); err != nil || m.client.IdentityInvalidated() {
				t.Fatalf("later health err=%v invalid=%v", err, m.client.IdentityInvalidated())
			}
		})
	}
}

func TestFailedHistoryReadIsUnavailable(t *testing.T) {
	core := &pacedCore{failHistory: true}
	m, p := boundDetailModel(t, core, "GRADLE_DAEMON")
	m.width, m.height = 160, 40
	loaded := m.fetchDetails(p)().(detailsLoadedMsg)
	if loaded.historyErr == nil || len(loaded.history) != 0 {
		t.Fatalf("history=%v err=%v", loaded.history, loaded.historyErr)
	}
	if loaded.diagnosticsErr != nil || loaded.lifecycleErr != nil {
		t.Fatalf("diag=%v life=%v", loaded.diagnosticsErr, loaded.lifecycleErr)
	}
	if m.client.IdentityInvalidated() {
		t.Fatal("history failure latched the binding")
	}
	updated, _ := m.Update(loaded)
	body := updated.(Model).View().Content
	if !strings.Contains(body, "History unavailable:") {
		t.Fatalf("missing unavailable copy:\n%s", body)
	}
	if strings.Contains(body, "RSS trend") || strings.Contains(body, "MEMORY TREND") {
		t.Fatalf("failed history rendered as an empty series:\n%s", body)
	}
}
