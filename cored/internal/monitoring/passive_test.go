package monitoring

import (
	"errors"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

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
	srv := NewService(Config{Sessions: registry})
	srv.passiveXcode[key] = "build"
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
	srv := NewService(Config{Sessions: registry})
	srv.passiveXcode[key] = "build"
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 3000}, "host")
	if len(srv.passiveXcode) != 0 {
		t.Fatal("already closed session retained passive tracking")
	}
}

func (*retryableSessionPersistence) OverlappingBuildSessions(int64, int64) ([]sessions.BuildSession, error) {
	return nil, nil
}

func TestPassiveSessionRetriesDerivedBuildWrite(t *testing.T) {
	st := &serviceStore{buildErr: errors.New("disk full")}
	registry := sessions.NewBuildSessionRegistry(nil, nil)
	if _, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "build", Ecosystem: "xcode", AnchorPID: 42, StartedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	key := passiveXcodeKey{pid: 42, startMs: 1000}
	srv := NewService(Config{Store: st, Sessions: registry})
	srv.passiveXcode[key] = "build"
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 2000}, "host")
	if len(srv.passiveXcode) != 1 {
		t.Fatal("lost pending build write")
	}
	st.buildErr = nil
	srv.syncPassiveXcodeSessions(model.Snapshot{SampledAtMs: 3000}, "host")
	if len(srv.passiveXcode) != 0 {
		t.Fatal("successful build retry kept passive tracking")
	}
	builds := st.builds
	if len(builds) != 1 || builds[0].EndTimeMs == nil || *builds[0].EndTimeMs != 2000 {
		t.Fatalf("retry did not preserve one original build window: %+v", builds)
	}
}
