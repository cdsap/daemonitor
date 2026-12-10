package sessions

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

var (
	ErrBuildSessionNotFound      = errors.New("build observation session not found")
	ErrBuildSessionAlreadyClosed = errors.New("build observation session already closed")
	ErrBuildSessionDuplicateOpen = errors.New("build observation session already open")
)

const (
	AssociationAmbiguous = "ambiguous"
)

// BuildSessionOpenRequest starts an explicit or passive build observation session.
type BuildSessionOpenRequest struct {
	SessionID         string `json:"session_id,omitempty"`
	Ecosystem         string `json:"ecosystem,omitempty"` // xcode | gradle | generic
	Mode              string `json:"mode,omitempty"`      // explicit | passive
	RootProjectPath   string `json:"root_project_path"`
	CommandLine       string `json:"command_line,omitempty"`
	BuildID           string `json:"build_id,omitempty"`
	CIJobID           string `json:"ci_job_id,omitempty"`
	HostID            string `json:"host_id,omitempty"`
	AnchorPID         int32  `json:"anchor_pid,omitempty"`
	AnchorStartTimeMs int64  `json:"anchor_start_time_ms,omitempty"`
	StartedAtMs       int64  `json:"started_at_ms,omitempty"`
}

// BuildSessionCloseRequest closes an active build observation session.
type BuildSessionCloseRequest struct {
	EndedAtMs int64  `json:"ended_at_ms,omitempty"`
	Outcome   string `json:"outcome,omitempty"`
}

// BuildSessionProcessSummary is one attributed process incarnation inside a build session.
type BuildSessionProcessSummary struct {
	PID                int32    `json:"pid"`
	StartTimeMs        int64    `json:"start_time_ms,omitempty"`
	Type               string   `json:"type,omitempty"`
	Name               string   `json:"name,omitempty"`
	Association        string   `json:"association"` // confirmed | inferred | ambiguous
	FirstRSSMB         *int64   `json:"first_rss_mb"`
	PeakRSSMB          *int64   `json:"peak_rss_mb"`
	LastRSSMB          *int64   `json:"last_rss_mb"`
	DeltaRSSMB         *int64   `json:"delta_rss_mb"`
	PeakFootprintBytes *int64   `json:"peak_footprint_bytes,omitempty"`
	CPUSeconds         *float64 `json:"cpu_seconds,omitempty"`
	DiskReadBytes      *int64   `json:"disk_read_bytes,omitempty"`
	DiskWriteBytes     *int64   `json:"disk_write_bytes,omitempty"`
	SampleCount        int      `json:"sample_count"`
	Notes              string   `json:"notes,omitempty"`
}

// BuildSessionRoleSummary aggregates observed processes by role/process_type inside one session.
type BuildSessionRoleSummary struct {
	Role               string   `json:"role"`
	ObservedProcesses  int      `json:"observed_processes"`
	MaxParallelism     int      `json:"max_parallelism"`
	PeakRSSMB          int64    `json:"peak_rss_mb"`
	PeakFootprintBytes *int64   `json:"peak_footprint_bytes,omitempty"`
	TotalCPUSeconds    *float64 `json:"total_cpu_seconds,omitempty"`
	DiskReadBytes      *int64   `json:"disk_read_bytes,omitempty"`
	DiskWriteBytes     *int64   `json:"disk_write_bytes,omitempty"`
}

// BuildSessionSummary is the persisted rollup returned for a build observation session.
type BuildSessionSummary struct {
	SchemaVersion           string                       `json:"schema_version"`
	SessionID               string                       `json:"session_id"`
	Ecosystem               string                       `json:"ecosystem,omitempty"`
	Mode                    string                       `json:"mode,omitempty"`
	RootProjectPath         string                       `json:"root_project_path"`
	CommandLine             string                       `json:"command_line,omitempty"`
	BuildID                 string                       `json:"build_id,omitempty"`
	CIJobID                 string                       `json:"ci_job_id,omitempty"`
	StartedAtMs             int64                        `json:"started_at_ms"`
	EndedAtMs               int64                        `json:"ended_at_ms"`
	Outcome                 string                       `json:"outcome,omitempty"`
	ConcurrentOverlap       bool                         `json:"concurrent_overlap,omitempty"`
	ObservedProcessCount    int                          `json:"observed_process_count,omitempty"`
	MaxParallelism          int                          `json:"max_parallelism,omitempty"`
	Processes               []BuildSessionProcessSummary `json:"processes"`
	Roles                   []BuildSessionRoleSummary    `json:"roles,omitempty"`
	TotalPeakRSSMB          int64                        `json:"total_peak_rss_mb"`
	TotalPeakFootprintBytes *int64                       `json:"total_peak_footprint_bytes,omitempty"`
	TotalCPUSeconds         *float64                     `json:"total_cpu_seconds,omitempty"`
	TotalDiskReadBytes      *int64                       `json:"total_disk_read_bytes,omitempty"`
	TotalDiskWriteBytes     *int64                       `json:"total_disk_write_bytes,omitempty"`
}

// BuildSession represents an active or completed build observation session.
type BuildSession struct {
	BuildSessionOpenRequest
	Closed    bool
	EndedAtMs int64
	Outcome   string
	Summary   *BuildSessionSummary
}

// DetailedSampleSource returns full incarnation-tagged samples inside a time window.
type DetailedSampleSource interface {
	SamplesInWindowDetailed(startMs, endMs int64) ([]model.Process, error)
}

// KotlinCompileSource reads stored Kotlin daemon compilations that overlap a session.
type KotlinCompileSource interface {
	KotlinCompilesOverlapping(startMs, endMs int64) ([]KotlinCompileWindow, error)
}

// BuildSessionPersistence persists opened/closed build observation sessions and attributed links.
type BuildSessionPersistence interface {
	SaveBuildSessionOpen(s BuildSession) error
	SaveBuildSessionSummary(s BuildSession, summary BuildSessionSummary) error
	ListBuildSessions(ecosystem string, limit int) ([]BuildSessionSummary, error)
	GetBuildSession(sessionID string) (*BuildSessionSummary, error)
	OverlappingBuildSessions(startMs, endMs int64) ([]BuildSession, error)
}

// BuildSessionRegistry manages live and persisted build observation sessions.
type BuildSessionRegistry struct {
	mu          sync.Mutex
	sessions    map[string]*BuildSession
	closedOrder []string
	detailed    DetailedSampleSource
	persist     BuildSessionPersistence
}

// NewBuildSessionRegistry creates a build session registry backed by detailed
// incarnation sample queries and optional durable SQLite persistence.
func NewBuildSessionRegistry(detailed DetailedSampleSource, persist BuildSessionPersistence) *BuildSessionRegistry {
	return &BuildSessionRegistry{
		sessions: make(map[string]*BuildSession),
		detailed: detailed,
		persist:  persist,
	}
}

func (r *BuildSessionRegistry) kotlinCompiles(s *BuildSession, endedAtMs int64) ([]KotlinCompileWindow, error) {
	if s == nil || !strings.EqualFold(s.Ecosystem, "gradle") {
		return nil, nil
	}
	source, ok := r.detailed.(KotlinCompileSource)
	if !ok || source == nil {
		return nil, nil
	}
	return source.KotlinCompilesOverlapping(s.StartedAtMs, endedAtMs)
}

func (r *BuildSessionRegistry) Open(req BuildSessionOpenRequest) (*BuildSession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := req.SessionID
	if id == "" {
		id = newBuildSessionID()
	}
	if existing, ok := r.sessions[id]; ok {
		if !existing.Closed {
			copy := *existing
			return &copy, ErrBuildSessionDuplicateOpen
		}
		return nil, ErrBuildSessionDuplicateOpen
	}
	if r.persist != nil {
		previous, err := r.persist.GetBuildSession(id)
		if err != nil && !errors.Is(err, ErrBuildSessionNotFound) {
			return nil, fmt.Errorf("read build session: %w", err)
		}
		if previous != nil {
			return nil, ErrBuildSessionDuplicateOpen
		}
	}
	if req.StartedAtMs <= 0 {
		req.StartedAtMs = time.Now().UnixMilli()
	}
	if req.Mode == "" {
		req.Mode = "explicit"
	}
	req.SessionID = id
	s := &BuildSession{BuildSessionOpenRequest: req}
	if r.persist != nil {
		if err := r.persist.SaveBuildSessionOpen(*s); err != nil {
			return nil, fmt.Errorf("persist open build session: %w", err)
		}
	}
	r.sessions[id] = s
	out := *s
	return &out, nil
}

func (r *BuildSessionRegistry) Close(id string, req BuildSessionCloseRequest) (*BuildSessionSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	s, ok := r.sessions[id]
	if !ok {
		if r.persist != nil {
			previous, err := r.persist.GetBuildSession(id)
			if err != nil {
				return nil, err
			}
			if previous != nil && previous.EndedAtMs > 0 {
				return previous, ErrBuildSessionAlreadyClosed
			}
		}
		return nil, ErrBuildSessionNotFound
	}
	if s.Closed {
		if s.Summary != nil {
			cp := *s.Summary
			return &cp, ErrBuildSessionAlreadyClosed
		}
		return nil, ErrBuildSessionAlreadyClosed
	}
	ended := req.EndedAtMs
	if ended <= 0 {
		ended = time.Now().UnixMilli()
	}
	if ended < s.StartedAtMs {
		ended = s.StartedAtMs
	}

	neighbors := make([]*BuildSession, 0, len(r.sessions))
	for _, other := range r.sessions {
		neighbors = append(neighbors, other)
	}
	if r.persist != nil {
		retained, err := r.persist.OverlappingBuildSessions(s.StartedAtMs, ended)
		if err != nil {
			return nil, fmt.Errorf("read overlapping build sessions: %w", err)
		}
		for i := range retained {
			neighbors = append(neighbors, &retained[i])
		}
	}
	var rawSamples []model.Process
	if r.detailed != nil {
		var err error
		rawSamples, err = r.detailed.SamplesInWindowDetailed(s.StartedAtMs, ended)
		if err != nil {
			return nil, fmt.Errorf("read session samples: %w", err)
		}
	}
	overlap := hasOverlappingSession(s, ended, neighbors)
	compiles, err := r.kotlinCompiles(s, ended)
	if err != nil {
		return nil, fmt.Errorf("read kotlin compile windows: %w", err)
	}
	summary := summarizeBuildSession(s, ended, req, overlap, rawSamples, neighbors, compiles)
	closed := *s
	closed.Closed = true
	closed.EndedAtMs = ended
	closed.Outcome = req.Outcome
	closed.Summary = summary
	if r.persist != nil {
		if err := r.persist.SaveBuildSessionSummary(closed, *summary); err != nil {
			return nil, fmt.Errorf("persist closed build session: %w", err)
		}
	}
	*s = closed
	if r.persist != nil {
		delete(r.sessions, id)
	} else {
		// In-memory-only callers have no durable history; keep a bounded recent cache.
		r.closedOrder = append(r.closedOrder, id)
		if len(r.closedOrder) > 128 {
			delete(r.sessions, r.closedOrder[0])
			r.closedOrder = r.closedOrder[1:]
		}
	}
	cp := *summary
	return &cp, nil
}

// ActiveCount returns how many build sessions are currently open.
func (r *BuildSessionRegistry) ActiveCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, s := range r.sessions {
		if !s.Closed {
			count++
		}
	}
	return count
}

// HasActiveAnchor reports whether an open build session already owns pid.
func (r *BuildSessionRegistry) HasActiveAnchor(pid int32) bool {
	if pid <= 0 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.sessions {
		if !s.Closed && s.AnchorPID == pid {
			return true
		}
	}
	return false
}

// List returns recent build sessions (persisted + any currently open in memory).
func (r *BuildSessionRegistry) List(ecosystem string, limit int) ([]BuildSessionSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if r.persist != nil {
		return r.persist.ListBuildSessions(ecosystem, limit)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]BuildSessionSummary, 0, len(r.sessions))
	for _, s := range r.sessions {
		if ecosystem != "" && !strings.EqualFold(s.Ecosystem, ecosystem) {
			continue
		}
		if s.Summary != nil {
			out = append(out, *s.Summary)
		} else {
			out = append(out, openBuildSessionSummary(s))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAtMs > out[j].StartedAtMs })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Get returns a single build session summary from memory or durable storage.
func (r *BuildSessionRegistry) Get(sessionID string) (*BuildSessionSummary, error) {
	r.mu.Lock()
	if s, ok := r.sessions[sessionID]; ok {
		if s.Summary != nil {
			cp := *s.Summary
			r.mu.Unlock()
			return &cp, nil
		}
		openSummary := openBuildSessionSummary(s)
		r.mu.Unlock()
		return &openSummary, nil
	}
	r.mu.Unlock()
	if r.persist != nil {
		return r.persist.GetBuildSession(sessionID)
	}
	return nil, nil
}

func openBuildSessionSummary(s *BuildSession) BuildSessionSummary {
	return BuildSessionSummary{
		SchemaVersion:   "daemonitor.observation.v1",
		SessionID:       s.SessionID,
		Ecosystem:       s.Ecosystem,
		Mode:            s.Mode,
		RootProjectPath: s.RootProjectPath,
		CommandLine:     s.CommandLine,
		StartedAtMs:     s.StartedAtMs,
		Outcome:         "running",
		Processes:       []BuildSessionProcessSummary{},
	}
}

func newBuildSessionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "obs-" + hex.EncodeToString(b[:])
}
