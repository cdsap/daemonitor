package monitoring

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

type serviceStore struct {
	snapshotWriter
	purgeErr  error
	buildErr  error
	builds    []builds.Build
	purge     func(time.Duration)
	samples   []builds.Sample
	summaries []sessions.RSSSummary
}

func (s *serviceStore) InsertBuild(b builds.Build) error {
	if s.buildErr == nil {
		s.builds = append(s.builds, b)
	}
	return s.buildErr
}
func (s *serviceStore) PurgeOlderThan(d time.Duration) (int64, error) {
	if s.purge != nil {
		s.purge(d)
	}
	return 0, s.purgeErr
}
func (*serviceStore) ResolveBazelServerIncarnation(string, int64, int64, int64) (string, int64, bool) {
	return "host", 100, true
}
func (s *serviceStore) BazelBuildWindowSamples(string, int64, int64, int64, int64) ([]builds.Sample, []sessions.RSSSummary, error) {
	return s.samples, s.summaries, nil
}

type serviceSource struct {
	snapshot model.Snapshot
	err      error
	collect  func(context.Context) (model.Snapshot, error)
}

func (s *serviceSource) Snapshot(ctx context.Context) (model.Snapshot, error) {
	if s.collect != nil {
		return s.collect(ctx)
	}
	return s.snapshot, s.err
}

func TestServiceLiveDataAndReadiness(t *testing.T) {
	source := &serviceSource{snapshot: model.Snapshot{SampledAtMs: 1000, Processes: []model.Process{{PID: 42}}}}
	store := &serviceStore{snapshotWriter: snapshotWriter{snapshotErr: errors.New("disk full")}}
	service := NewService(Config{Source: source, Store: store})
	service.Refresh(context.Background())
	view := service.Current()
	if !view.ProcessReady || view.PersistenceReady || view.PersistenceError != "process_snapshot" || view.Snapshot.Processes[0].PID != 42 {
		t.Fatalf("view=%+v", view)
	}
	store.snapshotErr = nil
	service.Refresh(context.Background())
	if view = service.Current(); !view.PersistenceReady || view.LastPersistedAtMs != 1000 {
		t.Fatalf("recovery=%+v", view)
	}
	source.err = errors.New("collection failed")
	source.snapshot.SampledAtMs = 2000
	service.Refresh(context.Background())
	if view = service.Current(); view.Snapshot.SampledAtMs != 1000 || view.LastPersistedAtMs != 1000 {
		t.Fatalf("failed collection replaced data: %+v", view)
	}
}

func TestCurrentIsDetachedFromSourceAndOtherReaders(t *testing.T) {
	path := "/project"
	source := &serviceSource{snapshot: model.Snapshot{SampledAtMs: 1000, Processes: []model.Process{{PID: 42, ProjectPath: &path}}}}
	service := NewService(Config{Source: source, Store: &serviceStore{}})
	service.Refresh(context.Background())
	path = "changed by source"
	view := service.Current()
	if *view.Snapshot.Processes[0].ProjectPath != "/project" {
		t.Fatal("source owns published memory")
	}
	path = "/project"
	var readers sync.WaitGroup
	for i := 0; i < 8; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for j := 0; j < 50; j++ {
				v := service.Current()
				*v.Snapshot.Processes[0].ProjectPath = "changed by reader"
			}
		}()
	}
	for i := 0; i < 50; i++ {
		service.Refresh(context.Background())
	}
	readers.Wait()
	if *service.Current().Snapshot.Processes[0].ProjectPath != "/project" {
		t.Fatal("reader mutated current data")
	}
}

type fakeTicker struct {
	ticks   chan time.Time
	resets  chan time.Duration
	stopped chan struct{}
}

func newFakeTicker() *fakeTicker {
	return &fakeTicker{make(chan time.Time, 1), make(chan time.Duration, 4), make(chan struct{})}
}
func (t *fakeTicker) C() <-chan time.Time   { return t.ticks }
func (t *fakeTicker) Reset(d time.Duration) { t.resets <- d }
func (t *fakeTicker) Stop()                 { close(t.stopped) }
func receive[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("timed out")
		var zero T
		return zero
	}
}

func TestRunCadencesCancellationAndBorrowedOwnership(t *testing.T) {
	ticks := make(chan *fakeTicker, 3)
	collected := make(chan struct{}, 4)
	hostRead := make(chan struct{}, 1)
	purged := make(chan time.Duration, 1)
	intervalChanged := make(chan time.Duration, 1)
	registry := sessions.NewBuildSessionRegistry(nil, nil)
	service := NewService(Config{
		Source: &serviceSource{collect: func(context.Context) (model.Snapshot, error) {
			collected <- struct{}{}
			return model.Snapshot{SampledAtMs: 1000}, nil
		}},
		Store: &serviceStore{purgeErr: errors.New("retention write failed"), purge: func(d time.Duration) { purged <- d }}, Sessions: registry,
		Interval: 5 * time.Second, HostInterval: 7 * time.Second, Retention: time.Hour,
		Now: func() time.Time { return time.Unix(123, 0) },
		Host: func(context.Context) telemetry.HostMetrics {
			hostRead <- struct{}{}
			return telemetry.HostMetrics{SampledAtMs: 2000}
		},
		NewTicker:       func(time.Duration) Ticker { tick := newFakeTicker(); ticks <- tick; return tick },
		SetPollInterval: func(d time.Duration) { intervalChanged <- d },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	process, host, retention := receive(t, ticks), receive(t, ticks), receive(t, ticks)
	receive(t, collected)
	opened, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "explicit", StartedAtMs: 1000})
	if err != nil {
		t.Fatal(err)
	}
	process.ticks <- time.Now()
	receive(t, collected)
	if d := receive(t, process.resets); d != time.Second {
		t.Fatalf("fast cadence=%v", d)
	}
	if d := receive(t, intervalChanged); d != time.Second {
		t.Fatalf("collector cadence=%v", d)
	}
	if _, err := registry.Close(opened.SessionID, sessions.BuildSessionCloseRequest{EndedAtMs: 2000}); err != nil {
		t.Fatal(err)
	}
	process.ticks <- time.Now()
	receive(t, collected)
	if d := receive(t, process.resets); d != 5*time.Second {
		t.Fatalf("idle cadence=%v", d)
	}
	host.ticks <- time.Now()
	receive(t, hostRead)
	retention.ticks <- time.Now()
	if d := receive(t, purged); d != time.Hour {
		t.Fatalf("retention=%v", d)
	}
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	for _, tick := range []*fakeTicker{process, host, retention} {
		receive(t, tick.stopped)
	}
	view := service.Current()
	if !view.ProcessReady || view.PersistenceReady || view.PersistenceError != "retention" {
		t.Fatalf("retention failure lost readiness distinction: %+v", view)
	}
	if view.Host.SampledAtMs != 2000 || !view.HostAt.Equal(time.Unix(123, 0)) {
		t.Fatalf("host=%+v", view)
	}
	if err := service.Run(context.Background()); err == nil {
		t.Fatal("restarted single-use service")
	}
}

func TestRunWaitsForInFlightCollection(t *testing.T) {
	started, exited := make(chan struct{}), make(chan struct{})
	service := NewService(Config{Source: &serviceSource{collect: func(ctx context.Context) (model.Snapshot, error) {
		close(started)
		<-ctx.Done()
		close(exited)
		return model.Snapshot{}, ctx.Err()
	}}, Store: &serviceStore{}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	receive(t, started)
	current := make(chan View, 1)
	go func() { current <- service.Current() }()
	if receive(t, current).ProcessReady {
		t.Fatal("uncompleted collection published data")
	}
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	receive(t, exited)
	if service.Current().ProcessReady {
		t.Fatal("canceled collection published a fabricated sample")
	}
}
