package monitoring

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

func (s *Service) Refresh(ctx context.Context) {
	s.work.Lock()
	defer s.work.Unlock()
	hostID := s.config.HostID
	result, err := (Coordinator{Source: s.config.Source, Writer: s.config.Store}).Poll(ctx, hostID)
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
	s.RecordPersistenceFailure("process_snapshot", result.PersistenceError)
	if result.PersistenceError == nil && s.config.ObserveWrite != nil {
		s.config.ObserveWrite(result.WriteDuration)
	}
	active := make(map[int64]struct{})
	for _, p := range snap.Processes {
		if p.Type == "GRADLE_DAEMON" {
			active[int64(p.PID)] = struct{}{}
		}
	}

	var newLines map[int64][]string
	var logErr error
	if s.config.Logs != nil {
		newLines, logErr = s.config.Logs.Poll(active)
	}
	if logErr != nil {
		log.Printf("daemon log collection failed: %v", logErr)
	}
	if s.config.BazelLogs != nil {
		s.config.BazelLogs.Poll(snap.Processes)
	}
	s.ingestKotlinCompiles(snap.Processes)
	if s.config.Agg != nil {
		for pid, lines := range newLines {
			for _, line := range lines {
				var evPtr *logs.Event
				if ev, ok := logs.ParseLine(line); ok {
					evPtr = &ev
				}
				for _, b := range s.config.Agg.OnLogLine(pid, line, evPtr) {
					s.RecordPersistenceFailure("build", s.config.Store.InsertBuild(b))
				}
			}
		}
	}
	if s.config.Profiles != nil {
		for _, b := range s.config.Profiles.Poll(ctx, snap.Processes) {
			s.PersistBazelBuildWithContext(b, snap.Processes, hostID)
		}
	}
	if s.config.BEP != nil {
		if closed, err := s.config.BEP.Poll(ctx); err == nil {
			for _, b := range closed {
				s.PersistBazelBuildWithContext(b, snap.Processes, hostID)
			}
		} else {
			log.Printf("Bazel build-event collection failed: %v", err)
		}
	}

	var gonePIDs []int64
	for pid := range s.prevActive {
		if _, ok := active[pid]; !ok {
			gonePIDs = append(gonePIDs, pid)
		}
	}
	for _, pid := range gonePIDs {
		if s.config.Agg == nil {
			continue
		}
		if b := s.config.Agg.OnDaemonGone(pid); b != nil {
			s.RecordPersistenceFailure("build", s.config.Store.InsertBuild(*b))
		}
	}

	s.prevActive = active
	s.mu.Lock()
	s.last = clone(snap)
	s.mu.Unlock()

	s.syncPassiveXcodeSessions(snap, hostID)
}

func (s *Service) ingestKotlinCompiles(processes []model.Process) {
	if s.config.KotlinLogs == nil || s.kotlinWindows == nil {
		return
	}
	active := map[int64]struct{}{}
	for _, p := range processes {
		if p.Type == "KOTLIN_DAEMON" {
			active[int64(p.PID)] = struct{}{}
		}
	}
	for _, line := range s.config.KotlinLogs.Poll(processes) {
		for _, b := range s.kotlinWindows.OnLine(line.PID, line.Line) {
			s.RecordPersistenceFailure("build", s.config.Store.InsertBuild(b))
		}
	}
	for _, b := range s.kotlinWindows.CloseAbsent(active) {
		s.RecordPersistenceFailure("build", s.config.Store.InsertBuild(b))
	}
}

func (s *Service) syncPassiveXcodeSessions(snap model.Snapshot, hostID string) {
	if s.config.Sessions == nil {
		return
	}
	seenXcode := make(map[passiveXcodeKey]model.Process)
	for _, p := range snap.Processes {
		if p.Type == classification.TypeXcodeBuild {
			seenXcode[passiveXcodeKey{pid: p.PID, startMs: p.StartTimeMs}] = p
		}
	}

	var openFailure error
	// Open passive sessions for newly discovered xcodebuild invocations not already
	// owned by an explicit `daemonitor-cli observe` session.
	for key, p := range seenXcode {
		if _, tracked := s.passiveXcode[key]; tracked {
			continue
		}
		if s.config.Sessions.HasActiveAnchor(p.PID) {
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
		if opened, err := s.config.Sessions.Open(sessions.BuildSessionOpenRequest{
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
	s.RecordPersistenceFailure("session_open", openFailure)

	for _, item := range toClose {
		summary, err := s.config.Sessions.Close(item.sessionID, sessions.BuildSessionCloseRequest{
			EndedAtMs: item.endedAtMs,
			Outcome:   "completed_no_outcome",
		})
		if err != nil && !errors.Is(err, sessions.ErrBuildSessionAlreadyClosed) {
			s.RecordPersistenceFailure("session_close", err)
			continue
		}
		if summary != nil {
			if err := s.PersistXcodeBuildFromSession(item.key.pid, *summary); err != nil {
				continue
			}
			delete(s.passiveXcode, item.key)
			delete(s.passiveCloseAt, item.key)
		}
	}
}

func (s *Service) PersistXcodeBuildFromSession(anchorPID int32, summary sessions.BuildSessionSummary) error {
	if s.config.Store == nil || !strings.EqualFold(summary.Ecosystem, "xcode") {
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
	err := s.config.Store.InsertBuild(builds.Build{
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
	s.RecordPersistenceFailure("xcode_build", err)
	return err
}

func (s *Service) PersistBazelBuildWithContext(b builds.Build, processes []model.Process, hostID string) {
	if b.CommandLine != nil {
		redacted := redaction.RedactCommandLine(*b.CommandLine)
		b.CommandLine = &redacted
	}
	if b.LogSnippet != "" {
		b.LogSnippet = redaction.RedactLogLine(b.LogSnippet)
	}
	if b.EndTimeMs != nil && *b.EndTimeMs >= b.StartTimeMs && s.config.Store != nil && b.DaemonPID > 0 {
		resolvedHost, serverStartMs := hostID, int64(0)
		for _, p := range processes {
			if p.Type == "BAZEL_SERVER" && int64(p.PID) == b.DaemonPID && p.StartTimeMs > 0 && p.StartTimeMs <= *b.EndTimeMs {
				serverStartMs = p.StartTimeMs
				break
			}
		}
		if serverStartMs == 0 {
			if h, start, ok := s.config.Store.ResolveBazelServerIncarnation(hostID, b.DaemonPID, b.StartTimeMs, *b.EndTimeMs); ok {
				resolvedHost, serverStartMs = h, start
			}
		}
		if serverStartMs > 0 {
			if b.DaemonIdentity == "" {
				b.DaemonIdentity = fmt.Sprintf("%s:%d:%d", resolvedHost, int32(b.DaemonPID), serverStartMs)
			}
			samples, summaries, err := s.config.Store.BazelBuildWindowSamples(resolvedHost, b.DaemonPID, serverStartMs, b.StartTimeMs, *b.EndTimeMs)
			if err == nil && len(samples) > 0 {
				b.PeakMemoryMB, b.AvgMemoryMB, b.PeakCPUPercent = builds.SummarizeSamples(samples)
				b.WindowSummaries = summaries
			}
		}
	}
	s.RecordPersistenceFailure("build", s.config.Store.InsertBuild(b))
}

// RecordPersistenceFailure includes durability failures from other consumers,
// such as history queries. Public diagnostics contain only operation names;
// full errors stay in local daemon logs.
func (s *Service) RecordPersistenceFailure(operation string, err error) {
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
