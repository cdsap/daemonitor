package api

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/monitoring"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/poll"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func (s *Server) loop(ctx context.Context) {
	currentInterval := s.interval
	t := time.NewTicker(currentInterval)
	defer t.Stop()
	purgeEvery := time.NewTicker(30 * time.Second)
	defer purgeEvery.Stop()
	hostEvery := s.hostInterval
	if hostEvery <= 0 {
		hostEvery = observe.DefaultCadences().Host
	}
	hostTick := time.NewTicker(hostEvery)
	defer hostTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.refresh(ctx)
			desired := s.desiredPollInterval()
			if desired != currentInterval {
				currentInterval = desired
				t.Reset(currentInterval)
				if s.Collector != nil {
					s.Collector.PollInterval = currentInterval
				}
			}
		case <-hostTick.C:
			s.refreshHost(ctx)
		case <-purgeEvery.C:
			_, err := s.Store.PurgeOlderThan(s.Retention)
			s.recordPersistenceFailure("retention", err)
		}
	}
}

func (s *Server) desiredPollInterval() time.Duration {
	base := s.baseInterval
	if base <= 0 {
		base = s.interval
	}
	if base <= fastPollInterval {
		return base
	}
	if s.Sessions != nil && s.Sessions.ActiveCount() > 0 {
		return fastPollInterval
	}
	s.mu.RLock()
	hasXcodeBuild := false
	for _, p := range s.last.Processes {
		if p.Type == poll.TypeXcodeBuild {
			hasXcodeBuild = true
			break
		}
	}
	s.mu.RUnlock()
	if hasXcodeBuild {
		return fastPollInterval
	}
	return base
}

func (s *Server) refresh(ctx context.Context) {
	hostID := ""
	if s.Collector != nil {
		hostID = s.Collector.HostID
	}
	if hostID == "" {
		hostID = platform.LocalHostID()
	}
	result, err := (monitoring.Coordinator{Source: s.Collector, Writer: s.Store}).Poll(ctx, hostID)
	if err != nil {
		log.Printf("process collection failed: %v", err)
		return
	}
	snap := result.Snapshot
	s.mu.Lock()
	if result.PersistenceError == nil {
		s.lastPersistedAtMs = snap.SampledAtMs
		s.persistenceError = ""
	}
	s.mu.Unlock()
	s.recordPersistenceFailure("process_snapshot", result.PersistenceError)
	if result.PersistenceError == nil && s.Collector != nil && s.Collector.Observe != nil {
		size := int64(-1)
		if info, err := os.Stat(s.DBPath); err == nil {
			size = info.Size()
		}
		s.Collector.Observe.ObserveStorageWrite(result.WriteDuration, size)
	}
	active := make(map[int64]struct{})
	for _, p := range snap.Processes {
		if p.Type == "GRADLE_DAEMON" {
			active[int64(p.PID)] = struct{}{}
		}
	}

	newLines, logErr := s.Logs.Poll(active)
	if logErr != nil {
		log.Printf("daemon log collection failed: %v", logErr)
	}
	if s.BazelLogs != nil {
		s.BazelLogs.Poll(snap.Processes)
	}
	for pid, lines := range newLines {
		for _, line := range lines {
			var evPtr *logs.Event
			if ev, ok := logs.ParseLine(line); ok {
				evPtr = &ev
			}
			for _, b := range s.Agg.OnLogLine(pid, line, evPtr) {
				s.recordPersistenceFailure("build", s.Store.InsertBuild(b))
			}
		}
	}

	if s.Profiles != nil {
		for _, b := range s.Profiles.Poll(ctx, snap.Processes) {
			s.persistBazelBuildWithContext(b, snap.Processes, hostID)
		}
	}
	if s.BEP != nil {
		if closed, err := s.BEP.Poll(ctx); err == nil {
			for _, b := range closed {
				s.persistBazelBuildWithContext(b, snap.Processes, hostID)
			}
		} else {
			log.Printf("Bazel build-event collection failed: %v", err)
		}
	}

	var gonePIDs []int64
	s.mu.RLock()
	for pid := range s.prevActive {
		if _, ok := active[pid]; !ok {
			gonePIDs = append(gonePIDs, pid)
		}
	}
	s.mu.RUnlock()
	for _, pid := range gonePIDs {
		if b := s.Agg.OnDaemonGone(pid); b != nil {
			s.recordPersistenceFailure("build", s.Store.InsertBuild(*b))
		}
	}

	s.mu.Lock()
	s.prevActive = active
	s.last = snap
	s.mu.Unlock()

	s.syncPassiveXcodeSessions(snap, hostID)
}

func (s *Server) syncPassiveXcodeSessions(snap model.Snapshot, hostID string) {
	if s.Sessions == nil {
		return
	}
	seenXcode := make(map[passiveXcodeKey]model.Process)
	for _, p := range snap.Processes {
		if p.Type == poll.TypeXcodeBuild {
			seenXcode[passiveXcodeKey{pid: p.PID, startMs: p.StartTimeMs}] = p
		}
	}

	var openFailure error
	s.mu.Lock()
	if s.passiveCloseAt == nil {
		s.passiveCloseAt = make(map[passiveXcodeKey]int64)
	}
	// Open passive sessions for newly discovered xcodebuild invocations not already
	// owned by an explicit `daemonitor-cli observe` session.
	for key, p := range seenXcode {
		if _, tracked := s.passiveXcode[key]; tracked {
			continue
		}
		if s.Sessions.HasActiveAnchor(p.PID) {
			continue
		}
		project := ""
		if p.ProjectPath != nil {
			project = *p.ProjectPath
		} else if p.WorkingDirectory != nil {
			project = *p.WorkingDirectory
		}
		startedAt := snap.SampledAtMs
		if p.StartTimeMs > 0 && p.StartTimeMs < startedAt {
			startedAt = p.StartTimeMs
		}
		if opened, err := s.Sessions.Open(sessions.BuildSessionOpenRequest{
			Ecosystem:         "xcode",
			Mode:              "passive",
			RootProjectPath:   project,
			CommandLine:       p.CommandLine,
			HostID:            hostID,
			AnchorPID:         p.PID,
			AnchorStartTimeMs: p.StartTimeMs,
			StartedAtMs:       startedAt,
		}); err == nil && opened != nil {
			s.passiveXcode[key] = opened.SessionID
		} else if err != nil {
			openFailure = err
		}
	}

	var toClose []struct {
		key       passiveXcodeKey
		sessionID string
		endedAtMs int64
	}
	for key, sessID := range s.passiveXcode {
		if _, alive := seenXcode[key]; !alive {
			if _, pending := s.passiveCloseAt[key]; !pending {
				s.passiveCloseAt[key] = snap.SampledAtMs
			}
			toClose = append(toClose, struct {
				key       passiveXcodeKey
				sessionID string
				endedAtMs int64
			}{key: key, sessionID: sessID, endedAtMs: s.passiveCloseAt[key]})
		}
	}
	s.mu.Unlock()
	s.recordPersistenceFailure("session_open", openFailure)

	for _, item := range toClose {
		summary, err := s.Sessions.Close(item.sessionID, sessions.BuildSessionCloseRequest{
			EndedAtMs: item.endedAtMs,
			Outcome:   "completed_no_outcome",
		})
		if err != nil && !errors.Is(err, sessions.ErrBuildSessionAlreadyClosed) {
			s.recordPersistenceFailure("session_close", err)
			continue
		}
		if summary != nil {
			if err := s.persistXcodeBuildFromSession(item.key.pid, *summary); err != nil {
				continue
			}
			s.mu.Lock()
			delete(s.passiveXcode, item.key)
			delete(s.passiveCloseAt, item.key)
			s.mu.Unlock()
		}
	}
}

func (s *Server) persistXcodeBuildFromSession(anchorPID int32, summary sessions.BuildSessionSummary) error {
	if s.Store == nil || !strings.EqualFold(summary.Ecosystem, "xcode") {
		return nil
	}
	endMs := summary.EndedAtMs
	durSec := float64(endMs-summary.StartedAtMs) / 1000.0
	if durSec < 0 {
		durSec = 0
	}
	status := builds.StatusCompletedNoOutcome
	switch strings.ToLower(summary.Outcome) {
	case "success":
		status = builds.StatusSuccess
	case "failed", "failure":
		status = builds.StatusFailed
	case "interrupted":
		status = builds.StatusInterrupted
	}
	var peakMem *int64
	if summary.TotalPeakRSSMB > 0 {
		v := summary.TotalPeakRSSMB
		peakMem = &v
	}
	var cmdPtr *string
	if summary.CommandLine != "" {
		c := summary.CommandLine
		cmdPtr = &c
	}
	pid := int64(anchorPID)
	if pid <= 0 && len(summary.Processes) > 0 {
		pid = int64(summary.Processes[0].PID)
	}
	err := s.Store.InsertBuild(builds.Build{
		BuildID:         summary.SessionID,
		DaemonPID:       pid,
		DaemonIdentity:  "xcode:" + summary.SessionID,
		CommandLine:     cmdPtr,
		ProjectPath:     summary.RootProjectPath,
		StartTimeMs:     summary.StartedAtMs,
		EndTimeMs:       &endMs,
		DurationSeconds: &durSec,
		PeakMemoryMB:    peakMem,
		InferredSource:  builds.SourceTerminal,
		FinalStatus:     status,
		Tool:            builds.ToolXcode,
	})
	s.recordPersistenceFailure("xcode_build", err)
	return err
}

func (s *Server) persistBazelBuild(b builds.Build) {
	s.mu.RLock()
	processes := s.last.Processes
	s.mu.RUnlock()
	hostID := ""
	if s.Collector != nil {
		hostID = s.Collector.HostID
	}
	s.persistBazelBuildWithContext(b, processes, hostID)
}

func (s *Server) persistBazelBuildWithContext(b builds.Build, processes []model.Process, hostID string) {
	if b.CommandLine != nil {
		redacted := poll.RedactCommandLine(*b.CommandLine)
		b.CommandLine = &redacted
	}
	if b.LogSnippet != "" {
		b.LogSnippet = poll.RedactLogLine(b.LogSnippet)
	}
	if b.EndTimeMs != nil && *b.EndTimeMs >= b.StartTimeMs && s.Store != nil && b.DaemonPID > 0 {
		resolvedHost, serverStartMs := hostID, int64(0)
		for _, p := range processes {
			if p.Type == "BAZEL_SERVER" && int64(p.PID) == b.DaemonPID && p.StartTimeMs > 0 && p.StartTimeMs <= *b.EndTimeMs {
				serverStartMs = p.StartTimeMs
				break
			}
		}
		if serverStartMs == 0 {
			if h, start, ok := s.Store.ResolveBazelServerIncarnation(hostID, b.DaemonPID, b.StartTimeMs, *b.EndTimeMs); ok {
				resolvedHost, serverStartMs = h, start
			}
		}
		if serverStartMs > 0 {
			if b.DaemonIdentity == "" {
				b.DaemonIdentity = store.ProcessInstanceID(resolvedHost, int32(b.DaemonPID), serverStartMs)
			}
			samples, summaries, err := s.Store.BazelBuildWindowSamples(resolvedHost, b.DaemonPID, serverStartMs, b.StartTimeMs, *b.EndTimeMs)
			if err == nil && len(samples) > 0 {
				b.PeakMemoryMB, b.AvgMemoryMB, b.PeakCPUPercent = builds.SummarizeSamples(samples)
				b.WindowSummaries = summaries
			}
		}
	}
	s.recordPersistenceFailure("build", s.Store.InsertBuild(b))
}

func (s *Server) refreshHost(ctx context.Context) {
	host := s.Collector.HostMetrics(ctx)
	s.mu.Lock()
	s.lastHost = host
	s.lastHostAt = time.Now()
	s.mu.Unlock()
}

// Keep public diagnostics to operation names; full errors stay in local daemon logs.
func (s *Server) recordPersistenceFailure(operation string, err error) {
	if err == nil {
		return
	}
	s.mu.Lock()
	changed := s.persistenceError != operation
	s.persistenceError = operation
	s.mu.Unlock()
	if changed {
		log.Printf("%s persistence failed: %v", operation, err)
	}
}
