package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/render"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

type tickMsg time.Time

type snapshotLoadedMsg struct {
	snap model.Snapshot
}

type snapshotFailedMsg struct {
	err error
}

type detailsLoadedMsg struct {
	pid             int64
	startMs         int64
	log             *logs.DaemonLog
	tail            *logs.Tail
	history         []model.Process
	builds          client.BuildsPayload
	buildsErr       error
	host            telemetry.HostMetrics
	hostErr         error
	capabilities    model.Capabilities
	capabilitiesErr error
	diagnostics     analysis.DiagnosticsResponse
	diagnosticsErr  error
	lifecycle       model.Lifecycle
	lifecycleErr    error
	err             error
}

type killFailure struct {
	pid int32
	err error
}

type killFinishedMsg struct {
	all       bool
	requested []model.Process
	failures  []killFailure
}

func (m Model) scheduleTick() tea.Cmd {
	return tea.Tick(m.pollInterval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m Model) fetchSnapshot() tea.Cmd {
	if m.client == nil {
		return func() tea.Msg {
			return snapshotFailedMsg{err: fmt.Errorf("no client")}
		}
	}
	c := m.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		snap, err := c.Processes(ctx)
		if err != nil {
			return snapshotFailedMsg{err: err}
		}
		return snapshotLoadedMsg{snap: snap}
	}
}

func (m Model) fetchDetails(p model.Process) tea.Cmd {
	if m.client == nil {
		return nil
	}
	c := m.client
	pid := int64(p.PID)
	startMs := p.StartTimeMs
	gradleDaemon := p.Type == "GRADLE_DAEMON"
	bazelServer := p.Type == "BAZEL_SERVER"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var logMeta *logs.DaemonLog
		var builds client.BuildsPayload
		var buildsErr error
		var tail *logs.Tail
		var err error
		if gradleDaemon {
			list, listErr := c.DaemonLogs(ctx)
			if listErr == nil {
				for i := range list {
					if list[i].PID == pid {
						logMeta = &list[i]
						break
					}
				}
			}
			t, tailErr := c.DaemonLogTail(ctx, pid)
			if tailErr != nil {
				err = tailErr
			} else {
				tail = &t
			}
			builds, buildsErr = c.BuildsForDaemon(ctx, pid, startMs, 20)
		}
		if bazelServer {
			list, listErr := c.DaemonLogs(ctx)
			if listErr == nil {
				logMeta = selectBazelDaemonLog(list, pid)
			}
			t, tailErr := c.DaemonLogTail(ctx, pid)
			if tailErr == nil {
				tail = &t
			} else if !isNotFoundError(tailErr) {
				err = tailErr
			}
			// Scope Bazel rows to this server incarnation (serverPid + start time) with metrics.
			builds, buildsErr = c.BuildsFiltered(ctx, client.BuildQuery{
				Limit:          20,
				PID:            pid,
				StartTimeMs:    startMs,
				Tool:           "BAZEL",
				IncludeMetrics: true,
			})
		}
		historySince := time.Now().Add(-30 * time.Minute).UnixMilli()
		if health, healthErr := c.Health(ctx); healthErr == nil {
			historySince, _ = client.CoreWindow(client.CoreClock(health), 30*time.Minute)
		}
		history, _ := c.HistoryFiltered(ctx, client.HistoryQuery{
			SinceMs:     historySince,
			Limit:       1000,
			PID:         pid,
			StartTimeMs: startMs,
		})
		host, hostErr := c.Host(ctx)
		capabilities, capabilitiesErr := c.Capabilities(ctx)
		diagnostics, diagnosticsErr := fetchDiagnostics(ctx, c, pid, startMs)
		lifecycle, lifecycleErr := fetchLifecycle(ctx, c, pid, startMs)
		return detailsLoadedMsg{
			pid: pid, startMs: startMs, log: logMeta, tail: tail, history: history.Processes,
			builds: builds, buildsErr: buildsErr, host: host, hostErr: hostErr,
			capabilities: capabilities, capabilitiesErr: capabilitiesErr,
			diagnostics: diagnostics, diagnosticsErr: diagnosticsErr,
			lifecycle: lifecycle, lifecycleErr: lifecycleErr, err: err,
		}
	}
}

func fetchDiagnostics(ctx context.Context, c *client.Client, pid, startMs int64) (analysis.DiagnosticsResponse, error) {
	if startMs <= 0 || pid <= 0 || pid > 1<<31-1 {
		return analysis.DiagnosticsResponse{}, fmt.Errorf("incarnation start time is missing")
	}
	health, err := c.Health(ctx)
	if err != nil {
		return analysis.DiagnosticsResponse{}, err
	}
	if health.HostID == "" {
		return analysis.DiagnosticsResponse{}, fmt.Errorf("core health has no host_id")
	}
	sinceMs, untilMs := client.CoreWindow(client.CoreClock(health), 30*time.Minute)
	return c.Diagnostics(ctx, client.DiagnosticsQuery{
		HostID: health.HostID, PID: int32(pid), CreateTimeMs: startMs,
		SinceMs: sinceMs, UntilMs: untilMs, Limit: analysis.MaxEvidenceSamples,
	})
}

func fetchLifecycle(ctx context.Context, c *client.Client, pid, startMs int64) (model.Lifecycle, error) {
	if startMs <= 0 || pid <= 0 || pid > 1<<31-1 {
		return model.Lifecycle{}, fmt.Errorf("incarnation start time is missing")
	}
	health, err := c.Health(ctx)
	if err != nil {
		return model.Lifecycle{}, err
	}
	if health.HostID == "" {
		return model.Lifecycle{}, fmt.Errorf("core health has no host_id")
	}
	sinceMs, untilMs := client.CoreWindow(client.CoreClock(health), 30*time.Minute)
	return c.Lifecycle(ctx, client.LifecycleQuery{
		HostID: health.HostID, PID: pid, CreateTimeMs: startMs,
		SinceMs: sinceMs, UntilMs: untilMs,
		Limit: model.MaxLifecycleLanes,
	})
}

func (m Model) killProcesses(req killRequest) tea.Cmd {
	terminate := m.terminate
	c := m.client
	return func() tea.Msg {
		msg := killFinishedMsg{all: req.all, requested: req.targets}
		for _, p := range req.targets {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			var err error
			if m.remoteHost != "" {
				err = fmt.Errorf("remote host %s does not allow process control", m.remoteHost)
			} else if c != nil && !c.CanControlLocal(ctx) {
				err = fmt.Errorf("local process control requires verified local storage and connection identity")
			} else {
				err = terminate(ctx, p.PID, p.StartTimeMs)
			}
			cancel()
			if err != nil {
				msg.failures = append(msg.failures, killFailure{pid: p.PID, err: err})
			}
		}
		return msg
	}
}

func killNotice(msg killFinishedMsg) (string, bool) {
	total := len(msg.requested)
	failed := len(msg.failures)
	if failed == 0 {
		if msg.all {
			return fmt.Sprintf("Sent termination signal to %d processes.", total), false
		}
		p := msg.requested[0]
		return fmt.Sprintf("Sent termination signal to %s pid %d.", render.TypeDisplay(p.Type), p.PID), false
	}
	first := msg.failures[0]
	if !msg.all {
		return fmt.Sprintf("Could not kill pid %d: %v", first.pid, first.err), true
	}
	text := fmt.Sprintf("Sent termination signal to %d of %d processes; pid %d: %v", total-failed, total, first.pid, first.err)
	if failed > 1 {
		text += fmt.Sprintf(" (+%d more failed)", failed-1)
	}
	return text, true
}

func selectBazelDaemonLog(list []logs.DaemonLog, pid int64) *logs.DaemonLog {
	var fallback *logs.DaemonLog
	for i := range list {
		if list[i].PID != pid {
			continue
		}
		if list[i].Tool != "" && !strings.EqualFold(list[i].Tool, "bazel") {
			continue
		}
		if list[i].Source == "command.log" {
			return &list[i]
		}
		if fallback == nil {
			fallback = &list[i]
		}
	}
	return fallback
}

func isNotFoundError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "HTTP 404")
}
