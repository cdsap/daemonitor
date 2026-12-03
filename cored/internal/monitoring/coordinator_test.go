package monitoring

import (
	"context"
	"errors"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

type snapshotSource struct{ err error }

func (s snapshotSource) Snapshot(context.Context) (model.Snapshot, error) {
	return model.Snapshot{SampledAtMs: 1000, Processes: []model.Process{{PID: 42}}}, s.err
}

type snapshotWriter struct {
	snapshotErr, lifecycleErr error
	observed                  bool
}

func (w *snapshotWriter) InsertSnapshotForHost(string, model.Snapshot) error { return w.snapshotErr }
func (w *snapshotWriter) ObserveProcesses(string, int64, []model.Process) error {
	w.observed = true
	return w.lifecycleErr
}

func TestPollDistinguishesLiveDataFromDurability(t *testing.T) {
	diskErr := errors.New("disk full")
	for _, tc := range []struct {
		name                      string
		snapshotErr, lifecycleErr error
	}{
		{"snapshot", diskErr, nil}, {"lifecycle", nil, diskErr}, {"both", diskErr, diskErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &snapshotWriter{snapshotErr: tc.snapshotErr, lifecycleErr: tc.lifecycleErr}
			result, err := (Coordinator{Source: snapshotSource{}, Writer: writer}).Poll(context.Background(), "host")
			if err != nil || !errors.Is(result.PersistenceError, diskErr) || result.Snapshot.Processes[0].PID != 42 {
				t.Fatalf("poll lost failure/live snapshot: %+v %v", result, err)
			}
		})
	}
}
func TestFailedCollectionDoesNotPersistFabricatedSamples(t *testing.T) {
	sourceErr := errors.New("unavailable")
	writer := &snapshotWriter{}
	_, err := (Coordinator{Source: snapshotSource{sourceErr}, Writer: writer}).Poll(context.Background(), "host")
	if !errors.Is(err, sourceErr) || writer.observed {
		t.Fatalf("collection failure = %v; persisted=%v", err, writer.observed)
	}
}
