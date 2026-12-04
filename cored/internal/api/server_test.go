package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/ipc"
	"github.com/cdsap/daemonitor/cored/internal/ipctest"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
)

func TestServerHealthAndProcessesOverUnixSocket(t *testing.T) {
	// Keep the endpoint short: macOS sun_path is ~104 bytes; Windows uses a named pipe.
	socket := ipctest.TempEndpoint(t, "core")
	db := filepath.Join(t.TempDir(), "core.sqlite")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         db,
		Cadences:       testCadences(200 * time.Millisecond),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Run(ctx)
	}()

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return ipc.Default.Dial(ctx, socket)
			},
		},
		Timeout: 3 * time.Second,
	}

	deadline := time.Now().Add(5 * time.Second)
	var health model.Health
	for {
		resp, err := client.Get("http://daemonitor/v1/health")
		if err == nil {
			defer resp.Body.Close()
			if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became ready: %v", err)
		}
		select {
		case runErr := <-errCh:
			t.Fatalf("server exited early: %v", runErr)
		case <-time.After(50 * time.Millisecond):
		}
	}

	if health.Status != "ok" {
		t.Fatalf("health=%+v", health)
	}
	if health.RetentionMs != time.Hour.Milliseconds() {
		t.Fatalf("retention_ms=%d want %d", health.RetentionMs, time.Hour.Milliseconds())
	}
	if health.HostID == "" || health.CoreInstanceID == "" || health.StorageID == "" {
		t.Fatalf("missing identity: %+v", health)
	}
	if health.PID <= 0 {
		t.Fatalf("pid=%d", health.PID)
	}

	// A delayed mutation from a previous incarnation must fail before endpoint work.
	stale, err := http.NewRequest(http.MethodPost, "http://daemonitor/v1/sessions", strings.NewReader(`{"session_id":"stale"}`))
	if err != nil {
		t.Fatal(err)
	}
	stale.Header.Set("X-Daemonitor-Core-Instance", "previous-instance")
	staleResponse, err := client.Do(stale)
	if err != nil {
		t.Fatal(err)
	}
	staleResponse.Body.Close()
	if staleResponse.StatusCode != http.StatusConflict {
		t.Fatalf("stale mutation status=%d", staleResponse.StatusCode)
	}

	capResp, err := client.Get("http://daemonitor/v1/capabilities")
	if err != nil {
		t.Fatal(err)
	}
	defer capResp.Body.Close()
	var caps model.Capabilities
	if err := json.NewDecoder(capResp.Body).Decode(&caps); err != nil {
		t.Fatal(err)
	}
	if caps.SchemaVersion != 1 || len(caps.Metrics) == 0 {
		t.Fatalf("capabilities=%+v", caps)
	}
	for _, m := range caps.Metrics {
		if m.Availability == "" {
			t.Fatalf("metric %s missing availability", m.MetricName)
		}
	}

	resp, err := client.Get("http://daemonitor/v1/processes")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var snap model.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Processes == nil {
		t.Fatal("expected processes array (possibly empty), got null")
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestObservationSessionAPIRejectsMalformedAndUnknownRequests(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "sessions-errors")
	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         filepath.Join(t.TempDir(), "core.sqlite"),
		Cadences:       testCadences(time.Hour),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return ipc.Default.Dial(ctx, socket)
	}}, Timeout: 3 * time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Get("http://daemonitor/v1/health")
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became ready: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	resp, err := client.Post("http://daemonitor/v1/observation-sessions/open", "application/json", bytes.NewBufferString("not-json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed open status=%d", resp.StatusCode)
	}
	resp, err = client.Post("http://daemonitor/v1/observation-sessions/close", "application/json", bytes.NewBufferString("{\"name\":\"missing\"}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown close status=%d", resp.StatusCode)
	}
	cancel()
	select {
	case <-errCh:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestBuildsEndpointFiltersByDaemonAndRejectsInvalidIdentifiers(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "builds")
	db := filepath.Join(t.TempDir(), "core.sqlite")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         db,
		Cadences:       testCadences(time.Hour),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []builds.Build{
		{BuildID: "other-daemon", DaemonPID: 7, DaemonIdentity: "uid-a", StartTimeMs: 500, FinalStatus: builds.StatusSuccess},
		{BuildID: "old", DaemonPID: 42, DaemonIdentity: "uid-a", StartTimeMs: 100, FinalStatus: builds.StatusSuccess},
		{BuildID: "new", DaemonPID: 42, DaemonIdentity: "uid-a", StartTimeMs: 300, FinalStatus: builds.StatusSuccess},
		{BuildID: "other-identity", DaemonPID: 42, DaemonIdentity: "uid-b", StartTimeMs: 400, FinalStatus: builds.StatusSuccess},
	} {
		if err := srv.Store.InsertBuild(b); err != nil {
			t.Fatal(err)
		}
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()
	client := &http.Client{
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return ipc.Default.Dial(ctx, socket)
		}},
		Timeout: 3 * time.Second,
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Get("http://daemonitor/v1/health")
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became ready: %v", err)
		}
		select {
		case runErr := <-errCh:
			t.Fatalf("server exited early: %v", runErr)
		case <-time.After(20 * time.Millisecond):
		}
	}

	t.Run("global query remains newest first", func(t *testing.T) {
		payload := getBuilds(t, client, "?limit=2")
		if payload.Count != 2 || len(payload.Builds) != 2 || payload.Builds[0].BuildID != "other-daemon" {
			t.Fatalf("payload=%+v", payload)
		}
	})
	t.Run("oversized query is bounded", func(t *testing.T) {
		payload := getBuilds(t, client, "?limit=999999")
		if payload.Count > 100 {
			t.Fatalf("unbounded payload count=%d", payload.Count)
		}
	})
	t.Run("daemon query filters and limits", func(t *testing.T) {
		payload := getBuilds(t, client, "?daemon_pid=42&daemon_identity=uid-a&limit=1")
		if payload.Count != 1 || len(payload.Builds) != 1 || payload.Builds[0].BuildID != "new" {
			t.Fatalf("payload=%+v", payload)
		}
	})
	t.Run("empty daemon query", func(t *testing.T) {
		payload := getBuilds(t, client, "?daemon_pid=99&daemon_identity=missing")
		if payload.Count != 0 || payload.Builds == nil {
			t.Fatalf("payload=%+v", payload)
		}
	})
	for _, query := range []string{
		"?daemon_pid=not-a-pid&daemon_identity=uid-a",
		"?daemon_pid=42",
		"?daemon_pid=42&daemon_identity=%20%20",
	} {
		resp, err := client.Get("http://daemonitor/v1/builds" + query)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("query %q status=%d", query, resp.StatusCode)
		}
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestBuildsPIDQueryUsesCoreResolvedDaemonIdentity(t *testing.T) {
	gradleHome := t.TempDir()
	logDir := filepath.Join(gradleHome, "daemon", "8.9")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "daemon-42.out.log"), []byte("2026-06-24T14:42:12.402-0700 [INFO] [x] DefaultDaemonContext[uid=current-uid, daemonOpts=-Xmx1g]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	socket := ipctest.TempEndpoint(t, "pid-builds")
	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         filepath.Join(t.TempDir(), "core.sqlite"),
		Cadences:       testCadences(time.Hour),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: gradleHome,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Store.Close()
	for _, b := range []builds.Build{
		{BuildID: "old", DaemonPID: 42, DaemonIdentity: "old-uid", StartTimeMs: 1, FinalStatus: builds.StatusSuccess},
		{BuildID: "current", DaemonPID: 42, DaemonIdentity: "current-uid", StartTimeMs: 2, FinalStatus: builds.StatusSuccess},
	} {
		if err := srv.Store.InsertBuild(b); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := srv.Logs.Poll(nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return ipc.Default.Dial(ctx, socket)
	}}, Timeout: 3 * time.Second}
	deadline := time.Now().Add(3 * time.Second)
	for {
		payload, requestErr := func() (buildsPayload, error) {
			resp, err := client.Get("http://daemonitor/v1/builds?pid=42")
			if err != nil {
				return buildsPayload{}, err
			}
			defer resp.Body.Close()
			var p buildsPayload
			err = json.NewDecoder(resp.Body).Decode(&p)
			return p, err
		}()
		if requestErr == nil {
			if len(payload.Builds) != 1 || payload.Builds[0].BuildID != "current" {
				t.Fatalf("scoped API builds=%v", payload.Builds)
			}
			cancel()
			<-errCh
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became ready: %v", requestErr)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEventsEndpointReturnsLifecycleJSON(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "events")
	db := filepath.Join(t.TempDir(), "core.sqlite")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         db,
		Cadences:       testCadences(time.Hour),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.ObserveProcesses("api-host", 1000, []model.Process{{
		PID: 99, Type: "GRADLE_DAEMON", CommandLine: "GradleDaemon", StartTimeMs: 500,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.ObserveProcesses("api-host", 2000, nil); err != nil {
		t.Fatal(err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return ipc.Default.Dial(ctx, socket)
			},
		},
		Timeout: 3 * time.Second,
	}

	deadline := time.Now().Add(5 * time.Second)
	var payload model.Events
	for {
		resp, reqErr := client.Get("http://daemonitor/v1/events?since_ms=0&limit=50")
		if reqErr == nil {
			defer resp.Body.Close()
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became ready: %v", reqErr)
		}
		select {
		case runErr := <-errCh:
			t.Fatalf("server exited early: %v", runErr)
		case <-time.After(50 * time.Millisecond):
		}
	}

	if payload.SchemaVersion != 1 || payload.Count < 2 || len(payload.Events) < 2 {
		t.Fatalf("events=%+v", payload)
	}
	types := map[string]int{}
	for _, ev := range payload.Events {
		types[ev.EventType]++
		if ev.SchemaVersion != 1 || ev.ProcessInstanceID == "" || ev.Source == "" {
			t.Fatalf("event=%+v", ev)
		}
	}
	if types["process.first_observed"] < 1 || types["process.disappearance_detected"] < 1 {
		t.Fatalf("missing lifecycle types: %v", types)
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

type buildsPayload struct {
	Count  int            `json:"count"`
	Builds []builds.Build `json:"builds"`
}

func getBuilds(t *testing.T, client *http.Client, query string) buildsPayload {
	t.Helper()
	resp, err := client.Get("http://daemonitor/v1/builds" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	var payload buildsPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestBEPWatchIngestsBazelBuildsAndFiltersByTool(t *testing.T) {
	bepPath := filepath.Join(t.TempDir(), "bep.ndjson")
	body := `{"started":{"uuid":"bep-api-1","startTimeMillis":"1700000000000","command":"build","workingDirectory":"/work/app","workspaceDirectory":"/work/app","serverPid":"4242"}}` + "\n" +
		`{"optionsParsed":{"cmdLine":["--client_env=AIDER_DAEMONITOR_596_TEST=private-test-value"]}}` + "\n" +
		`{"finished":{"overallSuccess":true,"exitCode":{"name":"SUCCESS","code":0},"finishTimeMillis":"1700000003000"}}` + "\n"
	if err := os.WriteFile(bepPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DAEMONITOR_BEP_WATCH", bepPath)

	socket := ipctest.TempEndpoint(t, "bep")
	db := filepath.Join(t.TempDir(), "core.sqlite")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         db,
		Cadences:       testCadences(50 * time.Millisecond),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.InsertBuild(builds.Build{
		BuildID: "gradle-1", DaemonPID: 9, StartTimeMs: 1, InferredSource: builds.SourceTerminal,
		FinalStatus: builds.StatusSuccess,
	}); err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()
	client := &http.Client{
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return ipc.Default.Dial(ctx, socket)
		}},
		Timeout: 3 * time.Second,
	}
	deadline := time.Now().Add(10 * time.Second)
	var payload buildsPayload
	for {
		resp, err := client.Get("http://daemonitor/v1/builds?tool=bazel")
		if err == nil {
			_ = json.NewDecoder(resp.Body).Decode(&payload)
			_ = resp.Body.Close()
			if payload.Count == 1 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("bazel build never ingested: payload=%+v err=%v", payload, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	got := payload.Builds[0]
	if got.BuildID != "bep-api-1" || got.Tool != builds.ToolBazel || got.InferredSource != builds.SourceBEP || got.FinalStatus != builds.StatusSuccess {
		t.Fatalf("build=%+v", got)
	}
	if got.Agent != "Aider" || got.AgentProvider != "configurable" {
		t.Fatalf("agent attribution was not persisted: %+v", got)
	}
	persisted, err := srv.Store.ListBuilds(10)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-test-value") {
		t.Fatal("environment value leaked into persisted builds")
	}
	gradle := getBuilds(t, client, "?tool=GRADLE")
	if gradle.Count != 1 || gradle.Builds[0].BuildID != "gradle-1" || gradle.Builds[0].Tool != builds.ToolGradle {
		t.Fatalf("gradle payload=%+v", gradle)
	}
	if all := getBuilds(t, client, ""); all.Count != 2 {
		t.Fatalf("all payload=%+v", all)
	}
	cancel()
	select {
	case <-errCh:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestHistoryEndpointSupportsPIDAndStartTimeFilters(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "histfilter")
	db := filepath.Join(t.TempDir(), "core.sqlite")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := app.New(runtimeconfig.Config{
		SocketPath:     socket,
		DBPath:         db,
		Cadences:       testCadences(time.Hour),
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour,
		GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	baseTs := int64(1_700_000_000_000)
	for i := 0; i < 5; i++ {
		ts := baseTs + int64(i)*30_000
		if err := srv.Store.InsertSnapshot(model.Snapshot{
			SampledAtMs: ts,
			Processes: []model.Process{
				{PID: 77, Type: "GRADLE_DAEMON", CommandLine: "java GradleDaemon", RSSMemoryMB: 400 + int64(i)*10, StartTimeMs: 1000, Status: "R", SampledAtMs: ts},
				{PID: 88, Type: "BAZEL_SERVER", CommandLine: "java A-server.jar", RSSMemoryMB: 300, StartTimeMs: 1000, Status: "R", SampledAtMs: ts},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := srv.Store.InsertSnapshot(model.Snapshot{
		SampledAtMs: baseTs + 5*30_000,
		Processes: []model.Process{
			{PID: 77, Type: "GRADLE_DAEMON", CommandLine: "java GradleDaemon", RSSMemoryMB: 900, StartTimeMs: 2000, Status: "R", SampledAtMs: baseTs + 5*30_000},
		},
	}); err != nil {
		t.Fatal(err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()
	httpClient := &http.Client{
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return ipc.Default.Dial(ctx, socket)
		}},
		Timeout: 3 * time.Second,
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := httpClient.Get("http://daemonitor/v1/health")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became healthy: %v", err)
		}
		time.Sleep(25 * time.Millisecond)
	}

	resp, err := httpClient.Get("http://daemonitor/v1/processes/history?since_ms=0&pid=77&start_time_ms=1000&limit=50")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d want 200", resp.StatusCode)
	}
	var hist model.History
	if err := json.NewDecoder(resp.Body).Decode(&hist); err != nil {
		t.Fatal(err)
	}
	if hist.Count != 5 || len(hist.Processes) != 5 {
		t.Fatalf("hist=%+v want 5 rows for pid=77 start=1000", hist)
	}
	for _, p := range hist.Processes {
		if p.PID != 77 || p.StartTimeMs != 1000 {
			t.Fatalf("unexpected row=%+v", p)
		}
	}

	badResp, err := httpClient.Get("http://daemonitor/v1/processes/history?since_ms=0&pid=-1")
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad pid status=%d want 400", badResp.StatusCode)
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}
