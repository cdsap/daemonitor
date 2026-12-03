package api

import (
	"encoding/json"
	"errors"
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

type retryableSessionPersistence struct {
	closeErr error
	summary  *sessions.BuildSessionSummary
}

func (*retryableSessionPersistence) SaveBuildSessionOpen(sessions.BuildSession) error { return nil }
func (p *retryableSessionPersistence) SaveBuildSessionSummary(_ sessions.BuildSession, summary sessions.BuildSessionSummary) error {
	if p.closeErr == nil {
		p.summary = &summary
	}
	return p.closeErr
}
func (*retryableSessionPersistence) ListBuildSessions(string, int) ([]sessions.BuildSessionSummary, error) {
	return nil, nil
}
func (p *retryableSessionPersistence) GetBuildSession(string) (*sessions.BuildSessionSummary, error) {
	return p.summary, nil
}

func TestPassiveSessionRetriesFailedClose(t *testing.T) {
	persistence := &retryableSessionPersistence{closeErr: errors.New("disk full")}
	registry := sessions.NewBuildSessionRegistry(nil, persistence)
	if _, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "build", AnchorPID: 42, StartedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	key := passiveXcodeKey{pid: 42, startMs: 1000}
	srv := &Server{Sessions: registry, passiveXcode: map[passiveXcodeKey]string{key: "build"}}
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 2000}, "host")
	if len(srv.passiveXcode) != 1 || registry.ActiveCount() != 1 {
		t.Fatal("failed close lost passive session tracking")
	}
	persistence.closeErr = nil
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 3000}, "host")
	if persistence.summary == nil || persistence.summary.EndedAtMs != 2000 {
		t.Fatalf("retry changed session window: %+v", persistence.summary)
	}
	if len(srv.passiveXcode) != 0 || registry.ActiveCount() != 0 {
		t.Fatal("successful retry did not close and release passive session")
	}
}

func TestPassiveSessionReleasesTrackingAfterExplicitClose(t *testing.T) {
	registry := sessions.NewBuildSessionRegistry(nil, nil)
	if _, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "build", AnchorPID: 42, StartedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Close("build", sessions.BuildSessionCloseRequest{EndedAtMs: 2000}); err != nil {
		t.Fatal(err)
	}
	key := passiveXcodeKey{pid: 42, startMs: 1000}
	srv := &Server{Sessions: registry, passiveXcode: map[passiveXcodeKey]string{key: "build"}}
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 3000}, "host")
	if len(srv.passiveXcode) != 0 {
		t.Fatal("already closed session retained passive tracking")
	}
}

func (*retryableSessionPersistence) OverlappingBuildSessions(int64, int64) ([]sessions.BuildSession, error) {
	return nil, nil
}

func TestPassiveSessionRetriesDerivedBuildWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.sqlite")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	registry := sessions.NewBuildSessionRegistry(nil, nil)
	if _, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "build", Ecosystem: "xcode", AnchorPID: 42, StartedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	key := passiveXcodeKey{pid: 42, startMs: 1000}
	srv := &Server{Store: st, Sessions: registry, passiveXcode: map[passiveXcodeKey]string{key: "build"}}
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 2000}, "host")
	if len(srv.passiveXcode) != 1 {
		t.Fatal("lost pending build write")
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	srv.Store = reopened
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 3000}, "host")
	if len(srv.passiveXcode) != 0 {
		t.Fatal("successful build retry kept passive tracking")
	}
	builds, err := reopened.ListBuilds(10)
	if err != nil || len(builds) != 1 || builds[0].EndTimeMs == nil || *builds[0].EndTimeMs != 2000 {
		t.Fatalf("retry did not preserve one original build window: %+v %v", builds, err)
	}
}

func TestHealthDistinguishesSampleReadinessFromStorageFailure(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "core.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: st, last: model.Snapshot{SampledAtMs: 1000}, lastPersistedAtMs: 900}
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
