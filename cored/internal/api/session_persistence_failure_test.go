package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestSessionOpenStorageFailureReturnsServerError(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "core.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	registry := sessions.NewBuildSessionRegistry(nil, st)
	srv := &Server{Sessions: registry}
	response := httptest.NewRecorder()
	srv.handleSessions(response, httptest.NewRequest(http.MethodPost, "/v1/sessions", strings.NewReader(`{"session_id":"build","started_at_ms":1000}`)))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", response.Code, response.Body.String())
	}
	if got := registry.ActiveCount(); got != 0 {
		t.Fatalf("failed request left %d active sessions", got)
	}
}

func TestHealthDistinguishesSampleReadinessFromStorageFailure(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "core.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: st}
	source := seedSnapshot(srv, model.Snapshot{SampledAtMs: 900})
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	source.snapshot = model.Snapshot{SampledAtMs: 1000}
	srv.monitoringService().Refresh(context.Background())
	response := httptest.NewRecorder()
	srv.handleHealth(response, httptest.NewRequest(http.MethodGet, "/v1/health", nil))
	var health model.Health
	if err := json.Unmarshal(response.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if !health.ProcessSampleReady || health.PersistenceReady || health.PersistenceError != "sample_count" || health.LastPersistedAtMs != 900 {
		t.Fatalf("health hid storage failure: %+v", health)
	}
}
