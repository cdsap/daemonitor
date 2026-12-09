package monitoring

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

// Store is the persistence surface consumed by monitoring, independent of its implementation.
type Store interface {
	SnapshotWriter
	InsertBuild(builds.Build) error
	PurgeOlderThan(time.Duration) (int64, error)
	ResolveBazelServerIncarnation(string, int64, int64, int64) (string, int64, bool)
	BazelBuildWindowSamples(string, int64, int64, int64, int64) ([]builds.Sample, []sessions.RSSSummary, error)
}
type GradleLogs interface {
	Poll(map[int64]struct{}) (map[int64][]string, error)
}
type BazelLogs interface{ Poll([]model.Process) }
type KotlinLogs interface {
	Poll([]model.Process) []logs.KotlinLine
}
type Profiles interface {
	Poll(context.Context, []model.Process) []builds.Build
}
type BuildEvents interface {
	Poll(context.Context) ([]builds.Build, error)
}
type BuildSessions interface {
	ActiveCount() int
	HasActiveAnchor(int32) bool
	Open(sessions.BuildSessionOpenRequest) (*sessions.BuildSession, error)
	Close(string, sessions.BuildSessionCloseRequest) (*sessions.BuildSessionSummary, error)
}
type Aggregator interface {
	OnLogLine(int64, string, *logs.Event) []builds.Build
	OnDaemonGone(int64) *builds.Build
}

// Ticker permits deterministic cadence tests, including changes to process cadence.
type Ticker interface {
	C() <-chan time.Time
	Reset(time.Duration)
	Stop()
}
type realTicker struct{ *time.Ticker }

func (t realTicker) C() <-chan time.Time { return t.Ticker.C }

// Config dependencies are borrowed. Run joins its polling work before returning.
// The composition root must also join any direct Refresh/RefreshHost calls before
// closing collectors and storage.
// Config and dependencies must not be replaced while the service is running.
type Config struct {
	Source                            SnapshotSource
	Store                             Store
	HostID                            string
	Host                              func(context.Context) telemetry.HostMetrics
	Logs                              GradleLogs
	BazelLogs                         BazelLogs
	KotlinLogs                        KotlinLogs
	Profiles                          Profiles
	BEP                               BuildEvents
	Agg                               Aggregator
	Sessions                          BuildSessions
	Interval, HostInterval, Retention time.Duration
	NewTicker                         func(time.Duration) Ticker
	Now                               func() time.Time
	ObserveWrite                      func(time.Duration)
	SetPollInterval                   func(time.Duration)
}

// Service serializes monitoring work and publishes an immutable current view.
// Run is single-use. Refresh may also be used by an embedding application that
// owns its cadence; it is serialized with Run's polling, host and retention work.
type Service struct {
	config            Config
	work              sync.Mutex
	runMu             sync.Mutex
	started           bool
	mu                sync.RWMutex
	last              model.Snapshot
	lastHost          telemetry.HostMetrics
	lastHostAt        time.Time
	lastPersistedAtMs int64
	persistenceError  string
	prevActive        map[int64]struct{}
	kotlinWindows     *builds.KotlinWindows
	passiveXcode      map[passiveXcodeKey]string
	passiveCloseAt    map[passiveXcodeKey]int64
}
type passiveXcodeKey struct {
	pid     int32
	startMs int64
}

const fastPollInterval = time.Second

func NewService(c Config) *Service {
	if c.Interval <= 0 {
		c.Interval = observe.DefaultCadences().ProcessOS
	}
	if c.HostInterval <= 0 {
		c.HostInterval = observe.DefaultCadences().Host
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.NewTicker == nil {
		c.NewTicker = func(d time.Duration) Ticker { return realTicker{time.NewTicker(d)} }
	}
	return &Service{config: c, last: model.Snapshot{Processes: []model.Process{}}, prevActive: map[int64]struct{}{}, passiveXcode: map[passiveXcodeKey]string{}, passiveCloseAt: map[passiveXcodeKey]int64{}, kotlinWindows: builds.NewKotlinWindows()}
}

func (s *Service) Run(ctx context.Context) error {
	s.runMu.Lock()
	if s.started {
		s.runMu.Unlock()
		return errors.New("monitoring service already started")
	}
	s.started = true
	s.runMu.Unlock()
	if s.config.Source == nil || s.config.Store == nil {
		return errors.New("monitoring requires a source and store")
	}
	if ctx.Err() != nil {
		return nil
	}
	s.Refresh(ctx)
	interval := s.config.Interval
	process := s.config.NewTicker(interval)
	defer process.Stop()
	host := s.config.NewTicker(s.config.HostInterval)
	defer host.Stop()
	retention := s.config.NewTicker(30 * time.Second)
	defer retention.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-process.C():
			s.Refresh(ctx)
			desired := s.desiredPollInterval()
			if desired != interval {
				interval = desired
				process.Reset(interval)
				if s.config.SetPollInterval != nil {
					s.config.SetPollInterval(interval)
				}
			}
		case <-host.C():
			s.RefreshHost(ctx)
		case <-retention.C():
			s.work.Lock()
			_, err := s.config.Store.PurgeOlderThan(s.config.Retention)
			s.RecordPersistenceFailure("retention", err)
			s.work.Unlock()
		}
	}
}

func (s *Service) desiredPollInterval() time.Duration {
	base := s.config.Interval
	if base <= fastPollInterval {
		return base
	}
	if s.config.Sessions != nil && s.config.Sessions.ActiveCount() > 0 {
		return fastPollInterval
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.last.Processes {
		if p.Type == classification.TypeXcodeBuild {
			return fastPollInterval
		}
	}
	return base
}

func (s *Service) RefreshHost(ctx context.Context) {
	if s.config.Host == nil {
		return
	}
	s.work.Lock()
	defer s.work.Unlock()
	host := s.config.Host(ctx)
	s.mu.Lock()
	s.lastHost = clone(host)
	s.lastHostAt = s.config.Now()
	s.mu.Unlock()
}

type View struct {
	HostID                         string
	Snapshot                       model.Snapshot
	Host                           telemetry.HostMetrics
	HostAt                         time.Time
	LastPersistedAtMs              int64
	PersistenceError               string
	ProcessReady, PersistenceReady bool
}

// Current returns a detached view so consumers cannot mutate published data.
func (s *Service) Current() View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return View{HostID: s.config.HostID, Snapshot: clone(s.last), Host: clone(s.lastHost), HostAt: s.lastHostAt,
		LastPersistedAtMs: s.lastPersistedAtMs, PersistenceError: s.persistenceError,
		ProcessReady:     s.last.SampledAtMs > 0,
		PersistenceReady: s.last.SampledAtMs > 0 && s.lastPersistedAtMs >= s.last.SampledAtMs && s.persistenceError == ""}
}
