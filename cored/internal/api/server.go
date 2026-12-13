package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/bazelprofile"
	"github.com/cdsap/daemonitor/cored/internal/bep"
	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/heap"
	"github.com/cdsap/daemonitor/cored/internal/ipc"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/monitoring"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/poll"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
	"github.com/shirou/gopsutil/v4/host"
)

// Server exposes a tiny HTTP API over local IPC (Unix socket or Windows named pipe).
type Server struct {
	SocketPath string
	DBPath     string
	Collector  *poll.Collector
	Logs       *logs.Watcher
	BazelLogs  *logs.BazelWatcher
	BEP        *bep.Watcher
	Profiles   *bazelprofile.Watcher
	Store      *store.Store
	Agg        *builds.Aggregator
	Sessions   *sessions.BuildSessionRegistry
	Retention  time.Duration

	monitorOnce  sync.Once
	monitor      *monitoring.Service
	interval     time.Duration
	hostInterval time.Duration
	hostID       string
	instanceID   string
	storageID    string
}

const (
	defaultQueryLimit      = 100
	maxQueryLimit          = 500
	maxHistoryQueryLimit   = 5000
	maxIncludeMetricsLimit = 20
	maxSessionNameBytes    = 256
	maxSessionProcesses    = 256
)

// Dependencies are supplied by the runtime composition root. The server owns
// their lifetime after construction succeeds.
type Dependencies struct {
	Collector *poll.Collector
	Logs      *logs.Watcher
	BazelLogs *logs.BazelWatcher
	BEP       *bep.Watcher
	Profiles  *bazelprofile.Watcher
	Store     *store.Store
	Agg       *builds.Aggregator
	Sessions  *sessions.BuildSessionRegistry
}

func NewServer(cfg runtimeconfig.Config, deps Dependencies) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if deps.Collector == nil || deps.Store == nil || deps.Logs == nil || deps.BazelLogs == nil || deps.BEP == nil || deps.Profiles == nil || deps.Agg == nil || deps.Sessions == nil {
		return nil, fmt.Errorf("server dependencies must be nonnil")
	}
	machineID, err := host.HostID()
	if err != nil || machineID == "" {
		machineID = platform.LocalHostID()
	}
	digest := sha256.Sum256([]byte("daemonitor-host-v1:" + machineID))
	hostID := hex.EncodeToString(digest[:])
	instanceID, err := store.NewOpaqueID()
	if err != nil {
		return nil, err
	}
	storageID, err := deps.Store.BindCoreIdentity(hostID, instanceID)
	if err != nil {
		return nil, fmt.Errorf("bind core storage identity: %w", err)
	}
	useHealthHostID(deps.Collector, hostID)
	return &Server{
		hostID: hostID, instanceID: instanceID, storageID: storageID,
		SocketPath:   cfg.SocketPath,
		DBPath:       cfg.DBPath,
		Collector:    deps.Collector,
		Logs:         deps.Logs,
		BazelLogs:    deps.BazelLogs,
		BEP:          deps.BEP,
		Profiles:     deps.Profiles,
		Store:        deps.Store,
		Sessions:     deps.Sessions,
		Agg:          deps.Agg,
		Retention:    cfg.Retention,
		interval:     cfg.Cadences.ProcessOS,
		hostInterval: cfg.Cadences.Host,
	}, nil
}

// useHealthHostID stores samples under the health host id. The OS hostname is a
// different string, and a lifecycle query uses the health id.
func useHealthHostID(collector *poll.Collector, hostID string) {
	if collector == nil || hostID == "" {
		return
	}
	if collector.HostID == "" || collector.HostID == platform.LocalHostID() {
		collector.HostID = hostID
	}
}

func (s *Server) Run(ctx context.Context) error {
	defer s.Store.Close()
	defer s.Collector.Close()
	ctx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	ln, err := ipc.Default.Listen(s.SocketPath)
	if err != nil {
		return err
	}
	defer ln.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/v1/capabilities", s.handleCapabilities)
	mux.HandleFunc("/v1/self", s.handleSelf)
	mux.HandleFunc("/v1/host", s.handleHost)
	mux.HandleFunc("/v1/host-correlation", s.handleHostCorrelation)
	mux.HandleFunc("/v1/processes", s.handleProcesses)
	mux.HandleFunc("/v1/processes/history", s.handleHistory)
	mux.HandleFunc("/v1/diagnostics", s.handleDiagnostics)
	mux.HandleFunc("/v1/processes/jvm-flags", s.handleJVMFlags)
	mux.HandleFunc("/v1/events", s.handleEvents)
	mux.HandleFunc("/v1/lifecycle", s.handleLifecycle)
	mux.HandleFunc("/v1/daemon-logs", s.handleDaemonLogs)
	mux.HandleFunc("/v1/daemon-logs/", s.handleDaemonLogTail)
	mux.HandleFunc("/v1/builds", s.handleBuilds)
	mux.HandleFunc("/v1/observation-sessions/open", s.handleObservationSessionOpen)
	mux.HandleFunc("/v1/observation-sessions/close", s.handleObservationSessionClose)
	mux.HandleFunc("/v1/sessions", s.handleSessions)
	mux.HandleFunc("/v1/sessions/", s.handleSessionByID)

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if expected := r.Header.Get("X-Daemonitor-Core-Instance"); expected != "" && expected != s.instanceID {
				http.Error(w, "core instance changed", http.StatusConflict)
				return
			}
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	// Join the scan loop before closing workers and storage.
	scanDone := make(chan struct{})
	defer func() { cancelRun(); <-scanDone }()
	// Serve immediately so health stays responsive while the first poll/log scan runs.
	go func() {
		defer close(scanDone)
		_ = s.monitoringService().Run(ctx)
	}()

	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if s.Sessions == nil {
		http.Error(w, "sessions unavailable", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		ecosystem := r.URL.Query().Get("ecosystem")
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if v, err := strconv.Atoi(raw); err == nil && v > 0 {
				limit = v
			}
		}
		list, err := s.Sessions.List(ecosystem, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{
			"count":    len(list),
			"sessions": list,
		})
	case http.MethodPost:
		var req sessions.BuildSessionOpenRequest
		if err := decodeJSONBody(r, &req); err != nil {
			http.Error(w, "malformed session body: "+err.Error(), http.StatusBadRequest)
			return
		}
		if req.CommandLine != "" {
			req.CommandLine = redaction.RedactCommandLine(req.CommandLine)
		}
		if req.HostID == "" {
			req.HostID = platform.LocalHostID()
		}
		opened, err := s.Sessions.Open(req)
		if err != nil {
			if err == sessions.ErrBuildSessionDuplicateOpen {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(opened)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSessionByID(w http.ResponseWriter, r *http.Request) {
	if s.Sessions == nil {
		http.Error(w, "sessions unavailable", http.StatusServiceUnavailable)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/sessions/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	sessionID := parts[0]

	if len(parts) == 1 && r.Method == http.MethodGet {
		summary, err := s.Sessions.Get(sessionID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if summary == nil {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		writeJSON(w, summary)
		return
	}

	if len(parts) == 2 && parts[1] == "close" && r.Method == http.MethodPost {
		var req sessions.BuildSessionCloseRequest
		if r.Body != nil && r.ContentLength != 0 {
			if err := decodeJSONBody(r, &req); err != nil {
				http.Error(w, "malformed close body: "+err.Error(), http.StatusBadRequest)
				return
			}
		}
		summary, err := s.Sessions.Close(sessionID, req)
		if err != nil {
			if err == sessions.ErrBuildSessionNotFound {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			if err == sessions.ErrBuildSessionAlreadyClosed && summary != nil {
				if err := s.monitoringService().PersistXcodeBuildFromSession(0, *summary); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				writeJSON(w, summary)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := s.monitoringService().PersistXcodeBuildFromSession(0, *summary); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, summary)
		return
	}

	http.NotFound(w, r)
}

func (s *Server) handleObservationSessionOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method must be POST", http.StatusMethodNotAllowed)
		return
	}
	var req sessions.OpenRequest
	if err := decodeJSONBody(r, &req); err != nil {
		http.Error(w, "malformed session body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if len(req.Name) > maxSessionNameBytes {
		http.Error(w, "name must not exceed 256 bytes", http.StatusBadRequest)
		return
	}
	if req.Association != sessions.AssociationConfirmed && req.Association != sessions.AssociationInferred {
		http.Error(w, "association must be confirmed or inferred", http.StatusBadRequest)
		return
	}
	if req.HostID == "" {
		req.HostID = platform.LocalHostID()
	}
	if len(req.Processes) == 0 {
		for _, process := range s.monitoringService().Current().Snapshot.Processes {
			if process.StartTimeMs > 0 {
				req.Processes = append(req.Processes, sessions.ProcessRef{
					HostID: req.HostID, PID: int64(process.PID), StartTimeMs: process.StartTimeMs, ProcessType: process.Type,
				})
				if len(req.Processes) > maxSessionProcesses {
					break
				}
			}
		}
	}
	if len(req.Processes) > maxSessionProcesses {
		http.Error(w, "processes must not exceed 256 entries", http.StatusBadRequest)
		return
	}
	for i := range req.Processes {
		if req.Processes[i].HostID == "" {
			req.Processes[i].HostID = req.HostID
		}
		if req.Processes[i].PID <= 0 || req.Processes[i].StartTimeMs <= 0 || req.Processes[i].HostID == "" {
			http.Error(w, "each process requires host_id, positive pid, and positive start_time_ms", http.StatusBadRequest)
			return
		}
	}
	response, existing, err := s.Store.OpenObservationSession(req, time.Now().UnixMilli())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing {
		writeJSON(w, response)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		return
	}
}

func (s *Server) handleObservationSessionClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method must be POST", http.StatusMethodNotAllowed)
		return
	}
	var req sessions.CloseRequest
	if err := decodeJSONBody(r, &req); err != nil {
		http.Error(w, "malformed session body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	response, err := s.Store.CloseObservationSession(req.Name, time.Now().UnixMilli())
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "observation session not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, response)
}

func decodeJSONBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return fmt.Errorf("request must contain one JSON object")
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	n, countErr := s.Store.Count()
	s.monitoringService().RecordPersistenceFailure("sample_count", countErr)
	view := s.monitoringService().Current()
	sampledAt, persistedAt, persistenceError := view.Snapshot.SampledAtMs, view.LastPersistedAtMs, view.PersistenceError
	writeJSON(w, model.Health{
		HostID: s.hostID, CoreInstanceID: s.instanceID, StorageID: s.storageID,
		ProcessSampleReady: sampledAt > 0,
		PersistenceReady:   sampledAt > 0 && persistedAt >= sampledAt && persistenceError == "",
		LastPersistedAtMs:  persistedAt,
		PersistenceError:   persistenceError,
		ProcessSampledAtMs: sampledAt,
		Status:             "ok",
		Version:            buildinfo.Version,
		Distribution:       buildinfo.Distribution,
		Socket:             s.SocketPath,
		SampleCount:        n,
		DBPath:             s.DBPath,
		RetentionMs:        s.Retention.Milliseconds(),
		PID:                os.Getpid(),
	})
}

func (s *Server) handleCapabilities(w http.ResponseWriter, _ *http.Request) {
	caps := s.Collector.Capabilities()
	metrics := make([]model.CapabilityMetric, 0, len(caps))
	for _, c := range caps {
		metrics = append(metrics, model.CapabilityMetric{
			MetricName:   c.MetricName,
			Availability: string(c.Availability),
			Unit:         c.Unit,
			Source:       c.Source,
			Platform:     c.Platform,
			Description:  c.Description,
		})
	}
	writeJSON(w, model.Capabilities{
		SchemaVersion:   1,
		Platform:        poll.Platform(),
		SampledAtMs:     time.Now().UnixMilli(),
		Metrics:         metrics,
		Diagnostics:     diagnosticsCapability(),
		Lifecycle:       lifecycleCapability(),
		HostCorrelation: hostCorrelationCapability(),
	})
}

func (s *Server) handleSelf(w http.ResponseWriter, _ *http.Request) {
	var snap observe.Snapshot
	if s.Collector != nil && s.Collector.Observe != nil {
		snap = s.Collector.Observe.Snapshot()
	}
	cadences := observe.DefaultCadences()
	probeConcurrency := observe.DefaultJVMProbeConcurrency
	if s.Collector != nil {
		cadences = s.Collector.Cadences
		if s.Collector.ProbeConcurrency >= 2 {
			probeConcurrency = s.Collector.ProbeConcurrency
		}
	}
	budget := heap.DefaultTimeout
	if s.Collector != nil && s.Collector.Heap != nil && s.Collector.Heap.Timeout > 0 {
		budget = s.Collector.Heap.Timeout
	}
	writeJSON(w, model.SelfMetrics{
		JVMProbeBudgetMs: budget.Milliseconds(),
		SchemaVersion:    1,
		Platform:         poll.Platform(),
		SampledAtMs:      time.Now().UnixMilli(),
		Metrics:          snap,
		Cadences: model.CollectorCadences{
			ProcessOSMs:       cadences.ProcessOS.Milliseconds(),
			HostMs:            cadences.Host.Milliseconds(),
			JVMHeapGCMs:       cadences.JVMHeapGC.Milliseconds(),
			JVMJITCodeCacheMs: cadences.JVMJITCodeCache.Milliseconds(),
			LinuxPSSMs:        cadences.LinuxPSS.Milliseconds(),
			ContainerJobMs:    cadences.ContainerJob.Milliseconds(),
		},
		ProbeConcurrency: probeConcurrency,
	})
}

func (s *Server) handleHost(w http.ResponseWriter, r *http.Request) {
	view := s.monitoringService().Current()
	host, at := view.Host, view.HostAt
	if at.IsZero() {
		s.monitoringService().RefreshHost(r.Context())
		host = s.monitoringService().Current().Host
	}
	writeJSON(w, host)
}

func (s *Server) handleProcesses(w http.ResponseWriter, _ *http.Request) {
	view := s.monitoringService().Current()
	writeJSON(w, struct {
		model.Snapshot
		HostContext analysis.LiveHostContext `json:"host_context"`
	}{view.Snapshot, analysis.CorrelateLiveHost(view.HostID, view.Snapshot, time.Now().UnixMilli())})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	sinceMs := time.Now().Add(-15 * time.Minute).UnixMilli()
	if raw := query.Get("since_ms"); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			sinceMs = v
		}
	}
	limit := defaultQueryLimit
	if raw := query.Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			if v > 0 && v <= maxHistoryQueryLimit {
				limit = v
			} else {
				limit = boundedLimit(v)
			}
		}
	}
	var pid, startTimeMs int64
	if raw := query.Get("pid"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			http.Error(w, "pid must be a positive integer", http.StatusBadRequest)
			return
		}
		pid = v
	}
	if raw := query.Get("start_time_ms"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			http.Error(w, "start_time_ms must be a positive integer", http.StatusBadRequest)
			return
		}
		startTimeMs = v
	}
	rows, err := s.Store.HistoryFiltered(store.HistoryFilter{
		SinceMs:     sinceMs,
		Limit:       limit,
		PID:         pid,
		StartTimeMs: startTimeMs,
		ProcessType: query.Get("type"),
		BuildSystem: query.Get("build_system"),
		Runtime:     query.Get("runtime"),
		Toolchain:   query.Get("toolchain"),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, model.History{
		SinceMs:   sinceMs,
		Count:     len(rows),
		Processes: rows,
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	sinceMs := int64(0)
	if raw := r.URL.Query().Get("since_ms"); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			sinceMs = v
		}
	}
	limit := defaultQueryLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			limit = boundedLimit(v)
		}
	}
	rows, err := s.Store.ListEvents(sinceMs, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, model.Events{
		SchemaVersion: 1,
		SinceMs:       sinceMs,
		Count:         len(rows),
		Events:        rows,
	})
}

func (s *Server) handleDaemonLogs(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/daemon-logs" {
		http.NotFound(w, r)
		return
	}
	all := s.Logs.List()
	if s.BazelLogs != nil {
		all = append(all, s.BazelLogs.List()...)
	}
	logs.Sort(all)
	writeJSON(w, map[string]any{
		"logs": all,
	})
}

func (s *Server) handleDaemonLogTail(w http.ResponseWriter, r *http.Request) {
	// /v1/daemon-logs/{pid}/tail
	path := strings.TrimPrefix(r.URL.Path, "/v1/daemon-logs/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 2 || parts[1] != "tail" {
		http.NotFound(w, r)
		return
	}
	pid, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		http.Error(w, "invalid pid", http.StatusBadRequest)
		return
	}
	var tail logs.Tail
	var ok bool
	source := r.URL.Query().Get("source")
	knownBazel := false
	if s.BazelLogs != nil {
		if source == "" {
			tail, ok = s.BazelLogs.TailFor(pid, "")
			knownBazel = ok
		} else if s.BazelLogs.HasPID(pid) {
			knownBazel = true
			tail, ok = s.BazelLogs.TailFor(pid, source)
		}
	}
	if !knownBazel {
		tail, ok = s.Logs.TailFor(pid)
	}
	if !ok {
		http.Error(w, "daemon log not found", http.StatusNotFound)
		return
	}
	writeJSON(w, tail)
}

func (s *Server) handleBuilds(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	includeMetrics := query.Get("include_metrics") == "true"
	limit := defaultQueryLimit
	if includeMetrics {
		limit = maxIncludeMetricsLimit
	}
	if raw := query.Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			if includeMetrics && v > maxIncludeMetricsLimit {
				http.Error(w, fmt.Sprintf("include_metrics requires limit <= %d", maxIncludeMetricsLimit), http.StatusBadRequest)
				return
			}
			limit = boundedLimit(v)
		}
	}
	var filters store.BuildFilters
	var rows []builds.Build
	var err error
	pidRaw, startRaw := query.Get("pid"), query.Get("start_time_ms")
	if startRaw != "" {
		pid, pidErr := strconv.ParseInt(pidRaw, 10, 64)
		startMs, startErr := strconv.ParseInt(startRaw, 10, 64)
		if pidErr != nil || startErr != nil || pid <= 0 || startMs <= 0 {
			http.Error(w, "pid and start_time_ms are required for daemon-scoped builds", http.StatusBadRequest)
			return
		}
		filters.PID = pid
		filters.DaemonStartTimeMs = startMs
		rows, err = s.Store.ListBuildsForDaemonSince(pid, startMs, limit)
	} else if pidRaw != "" {
		pid, parseErr := strconv.ParseInt(pidRaw, 10, 64)
		if parseErr != nil || pid <= 0 {
			http.Error(w, "invalid pid", http.StatusBadRequest)
			return
		}
		// Resolve identity in the core. Clients must not be able to turn this
		// into a PID-only query, which could mix history after PID reuse.
		if s.Logs != nil {
			filters.DaemonIdentity = s.Logs.DaemonIdentity(pid)
		}
		filters.PID = pid
		if filters.DaemonIdentity == "" {
			rows = []builds.Build{}
		}
	} else if query.Has("daemon_pid") || query.Has("daemon_identity") {
		pidRaw, identity := query.Get("daemon_pid"), query.Get("daemon_identity")
		if pidRaw == "" || strings.TrimSpace(identity) == "" {
			http.Error(w, "invalid daemon identifier", http.StatusBadRequest)
			return
		}
		pid, parseErr := strconv.ParseInt(pidRaw, 10, 64)
		if parseErr != nil || pid <= 0 {
			http.Error(w, "invalid daemon identifier", http.StatusBadRequest)
			return
		}
		filters.PID = pid
		filters.DaemonIdentity = strings.TrimSpace(identity)
	}
	filters.Project = query.Get("project")
	filters.Status = query.Get("status")
	filters.Tool = query.Get("tool")
	if rawSince := query.Get("since_ms"); rawSince != "" {
		sinceMs, parseErr := strconv.ParseInt(rawSince, 10, 64)
		if parseErr != nil || sinceMs < 0 {
			http.Error(w, "invalid since_ms", http.StatusBadRequest)
			return
		}
		filters.StartTimeMs = sinceMs
	}
	if rows == nil {
		rows, err = s.Store.ListBuildsFiltered(filters, limit)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	summary, err := s.Store.SummarizeBuilds(filters)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	includeLogs := query.Get("include_logs") == "true"
	var detailsByID map[string]*builds.BazelBuildDetails
	if includeMetrics && len(rows) > 0 {
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			if row.Tool == builds.ToolBazel {
				ids = append(ids, row.BuildID)
			}
		}
		if len(ids) > 0 {
			detailsByID, err = s.Store.GetBazelBuildDetailsBatch(ids)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
	}
	response := make([]buildResponse, 0, len(rows))
	for _, row := range rows {
		if includeMetrics && detailsByID != nil {
			row.BazelDetails = detailsByID[row.BuildID]
		}
		response = append(response, newBuildResponse(row, includeLogs, includeMetrics))
	}
	writeJSON(w, map[string]any{
		"count":   len(response),
		"summary": summary,
		"builds":  response,
	})
}

type buildResponse struct {
	BuildID         string                    `json:"build_id"`
	DaemonPID       int64                     `json:"daemon_pid"`
	StartTimeMs     int64                     `json:"start_time_ms"`
	EndTimeMs       *int64                    `json:"end_time_ms,omitempty"`
	FinalStatus     string                    `json:"final_status"`
	InferredSource  string                    `json:"inferred_source"`
	Agent           string                    `json:"agent"`
	AgentProvider   string                    `json:"agent_provider"`
	ProjectPath     string                    `json:"project_path"`
	DurationSeconds *float64                  `json:"duration_seconds"`
	PeakMemoryMB    *int64                    `json:"peak_memory_mb,omitempty"`
	AvgMemoryMB     *int64                    `json:"avg_memory_mb,omitempty"`
	PeakCPUPercent  *float64                  `json:"peak_cpu_percent,omitempty"`
	LogSnippet      string                    `json:"log_snippet,omitempty"`
	Tool            string                    `json:"tool,omitempty"`
	BazelProfile    *builds.BazelProfile      `json:"bazel_profile,omitempty"`
	BazelDetails    *builds.BazelBuildDetails `json:"bazel_details,omitempty"`
	WindowSummaries []sessions.RSSSummary     `json:"window_summaries,omitempty"`
}

func newBuildResponse(b builds.Build, includeLogs, includeMetrics bool) buildResponse {
	tool := string(b.Tool)
	if tool == "" {
		tool = string(builds.ToolGradle)
	}
	response := buildResponse{
		BuildID: b.BuildID, DaemonPID: b.DaemonPID, StartTimeMs: b.StartTimeMs, EndTimeMs: b.EndTimeMs,
		FinalStatus: string(b.FinalStatus), InferredSource: string(b.InferredSource),
		Agent: b.Agent, AgentProvider: b.AgentProvider, ProjectPath: b.ProjectPath,
		DurationSeconds: b.DurationSeconds, PeakMemoryMB: b.PeakMemoryMB, AvgMemoryMB: b.AvgMemoryMB,
		PeakCPUPercent: b.PeakCPUPercent, Tool: tool, BazelProfile: b.BazelProfile,
		WindowSummaries: b.WindowSummaries,
	}
	if includeLogs {
		response.LogSnippet = b.LogSnippet
	}
	if includeMetrics {
		response.BazelDetails = b.BazelDetails
	}
	return response
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func boundedLimit(value int) int {
	if value <= 0 || value > maxQueryLimit {
		return defaultQueryLimit
	}
	return value
}
