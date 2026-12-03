package sessions

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

type memorySessionStore struct {
	summaries map[string]BuildSessionSummary
}

func (s *memorySessionStore) SaveBuildSessionOpen(b BuildSession) error {
	s.summaries[b.SessionID] = openBuildSessionSummary(&b)
	return nil
}
func (s *memorySessionStore) SaveBuildSessionSummary(_ BuildSession, summary BuildSessionSummary) error {
	s.summaries[summary.SessionID] = summary
	return nil
}
func (s *memorySessionStore) GetBuildSession(id string) (*BuildSessionSummary, error) {
	b, ok := s.summaries[id]
	if !ok {
		return nil, nil
	}
	return &b, nil
}
func (*memorySessionStore) ListBuildSessions(string, int) ([]BuildSessionSummary, error) {
	return nil, nil
}
func (*memorySessionStore) OverlappingBuildSessions(int64, int64) ([]BuildSession, error) {
	return nil, nil
}

func TestDurableRegistryDoesNotRetainClosedSessions(t *testing.T) {
	store := &memorySessionStore{summaries: map[string]BuildSessionSummary{}}
	reg := NewBuildSessionRegistry(nil, store)
	for i := 0; i < 1024; i++ {
		id := fmt.Sprintf("build-%d", i)
		if _, err := reg.Open(BuildSessionOpenRequest{SessionID: id, StartedAtMs: 1000}); err != nil {
			t.Fatal(err)
		}
		if _, err := reg.Close(id, BuildSessionCloseRequest{EndedAtMs: 2000}); err != nil {
			t.Fatal(err)
		}
	}
	// Durability belongs to storage; registry memory must track only live sessions.
	if len(reg.sessions) != 0 {
		t.Fatalf("registry retains %d closed sessions", len(reg.sessions))
	}
	if _, err := reg.Open(BuildSessionOpenRequest{SessionID: "build-0"}); !errors.Is(err, ErrBuildSessionDuplicateOpen) {
		t.Fatalf("reopened persisted session: %v", err)
	}
	summary, err := reg.Close("build-0", BuildSessionCloseRequest{EndedAtMs: 3000})
	if !errors.Is(err, ErrBuildSessionAlreadyClosed) || summary == nil || summary.EndedAtMs != 2000 {
		t.Fatalf("lost idempotent result: %+v %v", summary, err)
	}
}

type failedSamples struct{ err error }

func (s failedSamples) SamplesInWindowDetailed(int64, int64) ([]model.Process, error) {
	return nil, s.err
}
func TestSessionSummaryReadFailureDoesNotBecomeAnEmptySuccess(t *testing.T) {
	readErr := errors.New("sample read failed")
	reg := NewBuildSessionRegistry(failedSamples{readErr}, nil)
	if _, err := reg.Open(BuildSessionOpenRequest{SessionID: "build", StartedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	summary, err := reg.Close("build", BuildSessionCloseRequest{EndedAtMs: 2000})
	if !errors.Is(err, readErr) || summary != nil || reg.ActiveCount() != 1 {
		t.Fatalf("read failure reported as closed: %+v %v", summary, err)
	}
}
