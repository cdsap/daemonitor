package monitoring_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/monitoring"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

// Only collection input is supplied by the test. Poll is the same application
// service api.Server.refresh uses, with the production SQLite writer.
type lifecycleSource struct{ snapshot model.Snapshot }

func (s *lifecycleSource) Snapshot(context.Context) (model.Snapshot, error) { return s.snapshot, nil }

func TestTransportFreeLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lifecycle.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	source := &lifecycleSource{}
	service := monitoring.Coordinator{Source: source, Writer: db}
	poll := func(at int64, processes ...model.Process) {
		t.Helper()
		source.snapshot = model.Snapshot{SampledAtMs: at, Processes: processes}
		result, err := service.Poll(context.Background(), "host")
		if err != nil || result.PersistenceError != nil {
			t.Fatalf("poll: %v; persistence: %v", err, result.PersistenceError)
		}
		if result.Snapshot.SampledAtMs != at || len(result.Snapshot.Processes) != len(processes) {
			t.Fatalf("live snapshot: %+v", result.Snapshot)
		}
	}
	first := model.Process{PID: 42, StartTimeMs: 1000, Type: "GRADLE_DAEMON", Name: "java", CommandLine: "first"}
	poll(2000, first)
	poll(3000, first)
	first.CommandLine = "changed"
	poll(4000, first)
	poll(5000)
	poll(6000)
	// Recompose against the same durable database, then observe PID reuse.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	service = monitoring.Coordinator{Source: source, Writer: db}
	second := first
	second.StartTimeMs = 7000
	poll(8000, second)
	poll(9000)
	samples, err := db.SamplesInWindowDetailed(2000, 9000)
	if err != nil || len(samples) != 4 {
		t.Fatalf("durable samples=%d err=%v", len(samples), err)
	}
	instances, err := db.CountInstances()
	if err != nil || instances != 2 {
		t.Fatalf("instances=%d err=%v", instances, err)
	}
	events, err := db.ListEvents(0, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind      string
		at, start int64
	}{
		{store.EventFirstObserved, 2000, 1000},
		{store.EventConfigurationObserved, 4000, 1000},
		{store.EventDisappearanceDetected, 5000, 1000},
		{store.EventFirstObserved, 8000, 7000},
		{store.EventDisappearanceDetected, 9000, 7000},
	}
	if len(events) != len(want) {
		t.Fatalf("events=%+v", events)
	}
	for i, w := range want {
		event := events[i]
		if event.EventType != w.kind || event.TimestampMs != w.at || event.ProcessInstanceID != store.ProcessInstanceID("host", 42, w.start) || event.Source != store.EventSourceProcessPoll || event.SchemaVersion != 1 {
			t.Fatalf("event %d=%+v; want %+v", i, event, w)
		}
	}
}
