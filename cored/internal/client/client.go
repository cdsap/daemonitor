// Package client is a thin local-IPC HTTP client for daemonitor-cored.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/ipc"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

const defaultTimeout = 3 * time.Second

// SessionCloseTimeout bounds durable rollup finalization, which can outlast a snapshot read.
const SessionCloseTimeout = 5 * time.Second

// Client talks to daemonitor-cored over local IPC (Unix socket or Windows named pipe).
type Client struct {
	binding *connectionBinding
	Socket  string
	HTTP    *http.Client
}

// New returns a client for the given IPC endpoint (--socket path or named pipe).
func New(socket string) *Client {
	return &Client{
		Socket: socket,
		HTTP: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return ipc.Default.Dial(ctx, socket)
				},
			},
			Timeout: defaultTimeout,
		},
	}
}

// Health fetches /v1/health.
func (c *Client) Health(ctx context.Context) (model.Health, error) {
	var h model.Health
	err := c.getJSON(ctx, "/v1/health", &h)
	return h, err
}

// Capabilities fetches /v1/capabilities.
func (c *Client) Capabilities(ctx context.Context) (model.Capabilities, error) {
	var caps model.Capabilities
	err := c.getJSON(ctx, "/v1/capabilities", &caps)
	return caps, err
}

// HostCorrelation fetches the live-only alignment for one incarnation window.
func (c *Client) HostCorrelation(ctx context.Context, hostID string, pid int32, createTimeMs, sinceMs, untilMs int64) (analysis.HostCorrelation, error) {
	params := url.Values{}
	params.Set("schema_version", strconv.Itoa(analysis.HostCorrelationSchemaVersion))
	params.Set("host_id", hostID)
	params.Set("pid", strconv.FormatInt(int64(pid), 10))
	params.Set("create_time_ms", strconv.FormatInt(createTimeMs, 10))
	params.Set("since_ms", strconv.FormatInt(sinceMs, 10))
	params.Set("until_ms", strconv.FormatInt(untilMs, 10))
	var result analysis.HostCorrelation
	err := c.getJSON(ctx, "/v1/host-correlation?"+params.Encode(), &result)
	return result, err
}

// Host fetches the latest machine-level metrics from `/v1/host`.
func (c *Client) Host(ctx context.Context) (telemetry.HostMetrics, error) {
	var host telemetry.HostMetrics
	err := c.getJSON(ctx, "/v1/host", &host)
	return host, err
}

// Processes fetches /v1/processes.
func (c *Client) Processes(ctx context.Context) (model.Snapshot, error) {
	var snap model.Snapshot
	err := c.getJSON(ctx, "/v1/processes", &snap)
	return snap, err
}

// HistoryQuery describes filters supported by /v1/processes/history.
type HistoryQuery struct {
	SinceMs     int64
	Limit       int
	PID         int64
	StartTimeMs int64
	BuildSystem string
	Runtime     string
	Toolchain   string
}

// History fetches recent process history.
func (c *Client) History(ctx context.Context, sinceMs int64, limit int) (model.History, error) {
	return c.HistoryFiltered(ctx, HistoryQuery{SinceMs: sinceMs, Limit: limit})
}

// HistoryFiltered fetches recent process history with optional PID / incarnation filters.
func (c *Client) HistoryFiltered(ctx context.Context, query HistoryQuery) (model.History, error) {
	params := url.Values{}
	params.Set("since_ms", strconv.FormatInt(query.SinceMs, 10))
	if query.Limit > 0 {
		params.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.PID > 0 {
		params.Set("pid", strconv.FormatInt(query.PID, 10))
	}
	if query.StartTimeMs > 0 {
		params.Set("start_time_ms", strconv.FormatInt(query.StartTimeMs, 10))
	}
	if query.BuildSystem != "" {
		params.Set("build_system", query.BuildSystem)
	}
	if query.Runtime != "" {
		params.Set("runtime", query.Runtime)
	}
	if query.Toolchain != "" {
		params.Set("toolchain", query.Toolchain)
	}
	var hist model.History
	err := c.getJSON(ctx, "/v1/processes/history?"+params.Encode(), &hist)
	return hist, err
}

// LifecycleQuery selects incarnation lanes from GET /v1/lifecycle.
type LifecycleQuery struct {
	HostID       string
	SinceMs      int64
	UntilMs      int64
	Limit        int
	PID          int64
	CreateTimeMs int64
	ProcessType  string
	Ecosystem    string
	SessionID    string
}

// Lifecycle fetches incarnation lanes for one host and window.
func (c *Client) Lifecycle(ctx context.Context, query LifecycleQuery) (model.Lifecycle, error) {
	params := url.Values{}
	params.Set("schema_version", strconv.Itoa(model.LifecycleSchemaVersion))
	params.Set("host_id", query.HostID)
	params.Set("since_ms", strconv.FormatInt(query.SinceMs, 10))
	params.Set("until_ms", strconv.FormatInt(query.UntilMs, 10))
	params.Set("limit", strconv.Itoa(query.Limit))
	if query.PID > 0 {
		params.Set("pid", strconv.FormatInt(query.PID, 10))
	}
	if query.CreateTimeMs > 0 {
		params.Set("create_time_ms", strconv.FormatInt(query.CreateTimeMs, 10))
	}
	if query.ProcessType != "" {
		params.Set("process_type", query.ProcessType)
	}
	if query.Ecosystem != "" {
		params.Set("ecosystem", query.Ecosystem)
	}
	if query.SessionID != "" {
		params.Set("session", query.SessionID)
	}
	var lanes model.Lifecycle
	err := c.getJSON(ctx, "/v1/lifecycle?"+params.Encode(), &lanes)
	return lanes, err
}

// DiagnosticsQuery is one complete incarnation selector for GET /v1/diagnostics.
type DiagnosticsQuery struct {
	HostID       string
	PID          int32
	CreateTimeMs int64
	SinceMs      int64
	UntilMs      int64
	Limit        int
}

// Diagnostics fetches rule assessments. An empty list means no rules ran.
func (c *Client) Diagnostics(ctx context.Context, query DiagnosticsQuery) (analysis.DiagnosticsResponse, error) {
	params := url.Values{}
	params.Set("schema_version", strconv.Itoa(analysis.EvidenceSchemaVersion))
	params.Set("host_id", query.HostID)
	params.Set("pid", strconv.FormatInt(int64(query.PID), 10))
	params.Set("create_time_ms", strconv.FormatInt(query.CreateTimeMs, 10))
	params.Set("since_ms", strconv.FormatInt(query.SinceMs, 10))
	params.Set("until_ms", strconv.FormatInt(query.UntilMs, 10))
	params.Set("limit", strconv.Itoa(query.Limit))
	var report analysis.DiagnosticsResponse
	err := c.getJSON(ctx, "/v1/diagnostics?"+params.Encode(), &report)
	if report.Diagnostics == nil {
		report.Diagnostics = []analysis.Diagnostic{}
	}
	return report, err
}

// Events fetches lifecycle events at or after sinceMs.
func (c *Client) Events(ctx context.Context, sinceMs int64, limit int) (model.Events, error) {
	path := "/v1/events?since_ms=" + strconv.FormatInt(sinceMs, 10) +
		"&limit=" + strconv.Itoa(limit)
	var events model.Events
	err := c.getJSON(ctx, path, &events)
	return events, err
}

// DaemonLogs lists discovered Gradle daemon logs.
func (c *Client) DaemonLogs(ctx context.Context) ([]logs.DaemonLog, error) {
	var payload struct {
		Logs []logs.DaemonLog `json:"logs"`
	}
	if err := c.getJSON(ctx, "/v1/daemon-logs", &payload); err != nil {
		return nil, err
	}
	return payload.Logs, nil
}

// DaemonLogTail fetches the retained redacted tail for one daemon PID.
func (c *Client) DaemonLogTail(ctx context.Context, pid int64) (logs.Tail, error) {
	var tail logs.Tail
	err := c.getJSON(ctx, "/v1/daemon-logs/"+strconv.FormatInt(pid, 10)+"/tail", &tail)
	return tail, err
}

// BuildsPayload is the /v1/builds response.
type BuildsPayload struct {
	Count   int           `json:"count"`
	Summary BuildSummary  `json:"summary"`
	Builds  []BuildRecord `json:"builds"`
}

type BuildSummary struct {
	Count                  int      `json:"count"`
	FailureCount           int      `json:"failure_count"`
	AverageDurationSeconds *float64 `json:"average_duration_seconds"`
	LatestStatus           string   `json:"latest_status"`
}

// BuildRecord is one build row from the core API.
type BuildRecord struct {
	BuildID         string                    `json:"build_id"`
	DaemonPID       int64                     `json:"daemon_pid"`
	StartTimeMs     int64                     `json:"start_time_ms"`
	EndTimeMs       *int64                    `json:"end_time_ms"`
	FinalStatus     string                    `json:"final_status"`
	InferredSource  string                    `json:"inferred_source"`
	Tool            string                    `json:"tool,omitempty"`
	Agent           string                    `json:"agent"`
	AgentProvider   string                    `json:"agent_provider"`
	ProjectPath     string                    `json:"project_path"`
	DurationSeconds *float64                  `json:"duration_seconds"`
	PeakMemoryMB    *int64                    `json:"peak_memory_mb,omitempty"`
	AvgMemoryMB     *int64                    `json:"avg_memory_mb,omitempty"`
	PeakCPUPercent  *float64                  `json:"peak_cpu_percent,omitempty"`
	LogSnippet      string                    `json:"log_snippet,omitempty"`
	BazelProfile    *builds.BazelProfile      `json:"bazel_profile,omitempty"`
	BazelDetails    *builds.BazelBuildDetails `json:"bazel_details,omitempty"`
	WindowSummaries []sessions.RSSSummary     `json:"window_summaries,omitempty"`
}

// BuildQuery describes the filters supported by the core build endpoint.
type BuildQuery struct {
	Limit          int
	SinceMs        int64
	StartTimeMs    int64
	PID            int64
	Project        string
	Status         string
	Tool           string
	IncludeLogs    bool
	IncludeMetrics bool
}

// Builds fetches recent builds.
func (c *Client) Builds(ctx context.Context, limit int) (BuildsPayload, error) {
	return c.BuildsFiltered(ctx, BuildQuery{Limit: limit})
}

// BuildsFiltered fetches builds with filters applied by daemonitor-cored.
func (c *Client) BuildsFiltered(ctx context.Context, query BuildQuery) (BuildsPayload, error) {
	params := url.Values{}
	if query.Limit > 0 {
		params.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.SinceMs > 0 {
		params.Set("since_ms", strconv.FormatInt(query.SinceMs, 10))
	}
	if query.StartTimeMs > 0 {
		params.Set("start_time_ms", strconv.FormatInt(query.StartTimeMs, 10))
	}
	if query.PID > 0 {
		params.Set("pid", strconv.FormatInt(query.PID, 10))
	}
	if query.Project != "" {
		params.Set("project", query.Project)
	}
	if query.Status != "" {
		params.Set("status", query.Status)
	}
	if query.Tool != "" {
		params.Set("tool", query.Tool)
	}
	if query.IncludeLogs {
		params.Set("include_logs", "true")
	}
	if query.IncludeMetrics {
		params.Set("include_metrics", "true")
	}
	path := "/v1/builds"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var payload BuildsPayload
	err := c.getJSON(ctx, path, &payload)
	return payload, err
}

// BuildsForDaemon fetches recent builds from the selected daemon lifetime.
func (c *Client) BuildsForDaemon(ctx context.Context, pid, startTimeMs int64, limit int) (BuildsPayload, error) {
	return c.BuildsFiltered(ctx, BuildQuery{Limit: limit, StartTimeMs: startTimeMs, PID: pid})
}

// OpenSession opens a persisted build observation session on daemonitor-cored.
func (c *Client) OpenSession(ctx context.Context, req sessions.BuildSessionOpenRequest) (sessions.BuildSession, error) {
	var opened sessions.BuildSession
	err := c.postJSON(ctx, "/v1/sessions", req, &opened)
	return opened, err
}

// CloseSession closes an active build observation session and returns its summary.
func (c *Client) CloseSession(ctx context.Context, sessionID string, req sessions.BuildSessionCloseRequest) (sessions.BuildSessionSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, SessionCloseTimeout)
	defer cancel()
	// Reuse the transport without letting the snapshot client's shorter timeout
	// preempt finalization. Never mutate the shared client used by concurrent reads.
	httpClient := *c.HTTP
	httpClient.Timeout = 0
	closeClient := *c
	closeClient.HTTP = &httpClient
	var summary sessions.BuildSessionSummary
	err := closeClient.postJSON(ctx, "/v1/sessions/"+url.PathEscape(sessionID)+"/close", req, &summary)
	return summary, err
}

// ListSessions fetches persisted build observation sessions.
func (c *Client) ListSessions(ctx context.Context, ecosystem string, limit int) ([]sessions.BuildSessionSummary, error) {
	params := url.Values{}
	if ecosystem != "" {
		params.Set("ecosystem", ecosystem)
	}
	if limit > 0 {
		params.Set("limit", strconv.Itoa(limit))
	}
	path := "/v1/sessions"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var payload struct {
		Sessions []sessions.BuildSessionSummary `json:"sessions"`
	}
	if err := c.getJSON(ctx, path, &payload); err != nil {
		return nil, err
	}
	return payload.Sessions, nil
}

// GetSession fetches a single persisted build observation session summary.
func (c *Client) GetSession(ctx context.Context, sessionID string) (sessions.BuildSessionSummary, error) {
	var summary sessions.BuildSessionSummary
	err := c.getJSON(ctx, "/v1/sessions/"+url.PathEscape(sessionID), &summary)
	return summary, err
}

func (c *Client) postJSON(ctx context.Context, path string, body any, dest any) error {
	if err := c.verifyIdentity(ctx); err != nil {
		return err
	}
	var payload json.RawMessage
	target := any(&payload)
	if dest == nil {
		target = nil
	}
	err := c.postJSONRaw(ctx, path, body, target)
	if check := c.verifyIdentity(ctx); check != nil {
		return check
	}
	if err != nil || dest == nil {
		return err
	}
	return json.Unmarshal(payload, dest)
}

func (c *Client) postJSONRaw(ctx context.Context, path string, body any, dest any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://daemonitor"+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	c.setIdentityHeader(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, errBody)
	}
	if dest == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(dest)
}

// Get forwards one allowlisted bridge read. The caller must already have rejected every other method and path.
func (c *Client) Get(ctx context.Context, method, path string) (int, []byte, error) {
	if method != http.MethodGet || !strings.HasPrefix(path, "/v1/") {
		return 0, nil, fmt.Errorf("method or path is not allowed")
	}
	if err := c.verifyIdentity(ctx); err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://daemonitor"+path, nil)
	if err != nil {
		return 0, nil, err
	}
	c.setIdentityHeader(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

func (c *Client) getJSON(ctx context.Context, path string, dest any) error {
	if err := c.verifyIdentity(ctx); err != nil {
		return err
	}
	var payload json.RawMessage
	err := c.getJSONRaw(ctx, path, &payload)
	if check := c.verifyIdentity(ctx); check != nil {
		return check
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(payload, dest)
}

func (c *Client) getJSONRaw(ctx context.Context, path string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://daemonitor"+path, nil)
	if err != nil {
		return err
	}
	c.setIdentityHeader(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, body)
	}
	return json.NewDecoder(resp.Body).Decode(dest)
}
