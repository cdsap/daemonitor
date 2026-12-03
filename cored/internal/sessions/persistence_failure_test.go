package sessions_test

import (
	"errors"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

type failingSessionPersistence struct {
	openErr  error
	closeErr error
}

func (p *failingSessionPersistence) SaveBuildSessionOpen(sessions.BuildSession) error {
	return p.openErr
}
func (p *failingSessionPersistence) SaveBuildSessionSummary(sessions.BuildSession, sessions.BuildSessionSummary) error {
	return p.closeErr
}
func (*failingSessionPersistence) ListBuildSessions(string, int) ([]sessions.BuildSessionSummary, error) {
	return nil, nil
}
func (*failingSessionPersistence) GetBuildSession(string) (*sessions.BuildSessionSummary, error) {
	return nil, sessions.ErrBuildSessionNotFound
}

func TestOpenPersistenceFailureLeavesSessionRetryable(t *testing.T) {
	diskErr := errors.New("disk full")
	persistence := &failingSessionPersistence{openErr: diskErr}
	registry := sessions.NewBuildSessionRegistry(nil, persistence)
	req := sessions.BuildSessionOpenRequest{SessionID: "build", StartedAtMs: 1000}
	opened, err := registry.Open(req)
	if !errors.Is(err, diskErr) || opened != nil {
		t.Fatalf("Open = (%v, %v), want no session and disk failure", opened, err)
	}
	if got := registry.ActiveCount(); got != 0 {
		t.Fatalf("active sessions = %d after failed persistence, want 0", got)
	}
	persistence.openErr = nil
	if _, err := registry.Open(req); err != nil {
		t.Fatalf("retry Open: %v", err)
	}
}

func TestClosePersistenceFailureLeavesSessionRetryable(t *testing.T) {
	diskErr := errors.New("disk full")
	persistence := &failingSessionPersistence{}
	registry := sessions.NewBuildSessionRegistry(nil, persistence)
	if _, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "build", StartedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	persistence.closeErr = diskErr
	req := sessions.BuildSessionCloseRequest{EndedAtMs: 2000, Outcome: "success"}
	summary, err := registry.Close("build", req)
	if !errors.Is(err, diskErr) || summary != nil {
		t.Fatalf("Close = (%v, %v), want no summary and disk failure", summary, err)
	}
	if got := registry.ActiveCount(); got != 1 {
		t.Fatalf("active sessions = %d after failed persistence, want 1", got)
	}
	persistence.closeErr = nil
	if _, err := registry.Close("build", req); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got := registry.ActiveCount(); got != 0 {
		t.Fatalf("active sessions = %d after successful retry, want 0", got)
	}
}

func (*failingSessionPersistence) OverlappingBuildSessions(int64, int64) ([]sessions.BuildSession, error) {
	return nil, nil
}
