package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/monitoring"
	"github.com/cdsap/daemonitor/cored/internal/store"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestProcessesCorrelatesCapturedHostNotCurrentHostOrHistory(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "context.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UnixMilli()
	source := &fixedSnapshot{snapshot: model.Snapshot{SampledAtMs: now,
		Host:      telemetry.HostMetrics{Scope: telemetry.ScopeHost, SampledAtMs: now, ThermalState: telemetry.StringAvailable("nominal", now, "captured")},
		Processes: []model.Process{{PID: 42, StartTimeMs: 1, SampledAtMs: now}}}}
	s := &Server{Store: st}
	s.monitor = monitoring.NewService(monitoring.Config{Source: source, Store: st, HostID: "source-host",
		Host: func(context.Context) telemetry.HostMetrics {
			return telemetry.HostMetrics{Scope: telemetry.ScopeHost, SampledAtMs: now, ThermalState: telemetry.StringAvailable("heavy", now, "current")}
		}})
	s.monitor.Refresh(context.Background())
	s.monitor.RefreshHost(context.Background())
	w := httptest.NewRecorder()
	s.handleProcesses(w, httptest.NewRequest("GET", "/v1/processes", nil))
	var response struct {
		model.Snapshot
		HostContext analysis.LiveHostContext `json:"host_context"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.HostContext.Mode != "live_only" || response.HostContext.HostID != "source-host" || response.HostContext.Host["thermal_state"].Value != "nominal" || response.HostContext.AlignedProcessCount != 1 {
		t.Fatalf("%s", w.Body.String())
	}
	if response.Processes[0].PID != 42 || *response.Host.ThermalState.Value != "nominal" {
		t.Fatal("legacy response changed")
	}
	w = httptest.NewRecorder()
	s.handleHistory(w, httptest.NewRequest("GET", "/v1/processes/history?since_ms=1", nil))
	var history map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &history); err != nil {
		t.Fatal(err)
	}
	if _, exists := history["host_context"]; exists {
		t.Fatal("history joined live host")
	}
	if _, exists := history["host"]; exists {
		t.Fatal("history includes live host")
	}
}
