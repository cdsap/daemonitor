package remote

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/ipctest"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
	_ "modernc.org/sqlite"
)

func TestRemotePackageDoesNotImportStorageOrSignals(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "-json", "github.com/cdsap/daemonitor/cored/internal/remote")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg struct{ ImportPath string }
		if err := dec.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatal(err)
		}
		switch pkg.ImportPath {
		case "database/sql", "modernc.org/sqlite", "github.com/mattn/go-sqlite3",
			"github.com/shirou/gopsutil/v4/process", "os/signal", "golang.org/x/sys/unix":
			t.Errorf("remote imports %s", pkg.ImportPath)
		}
	}
}

func TestDialSSHRejectsAliasBeforeStarting(t *testing.T) {
	if _, err := DialSSH(context.Background(), "-oProxyCommand=id"); err == nil {
		t.Fatal("unsafe alias started ssh")
	}
}

func TestServeCancelStopsTheRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader, writer := io.Pipe()
	defer writer.Close()
	called := false
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, reader, io.Discard, func(context.Context, string, string) (int, []byte, error) {
			called = true
			return 200, []byte("ok"), nil
		})
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || called {
			t.Fatalf("err=%v called=%v", err, called)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel left the bridge blocked")
	}
}

func TestServeRejectsOversizedAndContinuesAfterMalformed(t *testing.T) {
	oversized := bytes.Repeat([]byte("a"), MaxFrameBytes+1)
	err := Serve(context.Background(), bytes.NewReader(append(oversized, '\n')), io.Discard, func(context.Context, string, string) (int, []byte, error) {
		t.Fatal("oversized frame reached the core")
		return 0, nil, nil
	})
	if err == nil {
		t.Fatal("oversized frame was accepted")
	}

	var out bytes.Buffer
	called := 0
	in := strings.NewReader("not-json\n{\"version\":2,\"id\":\"a\",\"method\":\"GET\",\"path\":\"/v1/health\"}\n{\"version\":1,\"id\":\"b\",\"method\":\"GET\",\"path\":\"/v1/health\"}\n")
	if err := Serve(context.Background(), in, &out, func(context.Context, string, string) (int, []byte, error) {
		called++
		return 200, []byte(`{"status":"ok"}`), nil
	}); err != nil {
		t.Fatal(err)
	}
	if called != 1 || strings.Count(out.String(), `"status":400`) != 2 || !strings.Contains(out.String(), `"status":200`) {
		t.Fatalf("called=%d out=%s", called, out.String())
	}
}

func TestHandleTruncatesWithoutKeepingTheTail(t *testing.T) {
	body := bytes.Repeat([]byte("a"), MaxFrameBytes+8)
	copy(body[len(body)-4:], []byte("tail"))
	resp := Handle(context.Background(), Request{Version: 1, ID: "1", Method: "GET", Path: "/v1/health"}, func(context.Context, string, string) (int, []byte, error) {
		return 200, body, nil
	})
	if !resp.Truncated || len(resp.Body) != MaxFrameBytes || strings.Contains(resp.Body, "tail") {
		t.Fatalf("truncated=%v len=%d", resp.Truncated, len(resp.Body))
	}
}

func TestFrameTransportDoesNotRetryACanceledRequest(t *testing.T) {
	var written bytes.Buffer
	transport := &FrameTransport{Out: &written}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req = req.WithContext(ctx)
	if _, err := transport.RoundTrip(req); !errors.Is(err, context.Canceled) || written.Len() != 0 {
		t.Fatalf("err=%v written=%d", err, written.Len())
	}
	req, err = http.NewRequest(http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.RoundTrip(req); err == nil || written.Len() != 0 {
		t.Fatalf("retry err=%v written=%d", err, written.Len())
	}
}

func TestUnboundFrameClientCannotControlLocal(t *testing.T) {
	c := &client.Client{Socket: "ssh:build-host", HTTP: &http.Client{Transport: &FrameTransport{}}}
	if c.CanControlLocal(context.Background()) {
		t.Fatal("remote frame client can signal local processes")
	}
}

func TestBridgeReconnectKeepsCoreIdentityAndDropsTheOldSession(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "r5")
	db := filepath.Join(t.TempDir(), "core.sqlite")
	cadence := observe.DefaultCadences()
	cadence.ProcessOS = time.Hour
	cadence.Host = time.Hour
	cadence.JVMHeapGC = time.Hour
	cadence.JVMJITCodeCache = time.Hour
	cadence.LinuxPSS = time.Hour
	cadence.ContainerJob = time.Hour
	ctx, stopCore := context.WithCancel(context.Background())
	defer stopCore()
	srv, err := app.New(runtimeconfig.Config{
		SocketPath: socket, DBPath: db, Cadences: cadence,
		JVMProbeBudget: runtimeconfig.Default().JVMProbeBudget,
		Retention:      time.Hour, GradleUserHome: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Run(ctx) }()

	local := client.New(socket)
	deadline := time.Now().Add(8 * time.Second)
	var health model.Health
	for {
		health, err = local.Health(context.Background())
		if err == nil && health.HostID != "" && health.CoreInstanceID != "" && health.StorageID != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("core never became ready: %v", err)
		}
		time.Sleep(30 * time.Millisecond)
	}
	before := waitStableCounts(t, db)

	bridgeCtx, stopBridge := context.WithCancel(context.Background())
	defer stopBridge()
	bridge := client.New(socket)
	if err := bridge.Bind(health, db); err != nil {
		t.Fatal(err)
	}
	transport := Pair(bridgeCtx, bridge.Get)
	remoteClient := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	for _, path := range []string{"/v1/health", "/v1/processes", "/v1/capabilities"} {
		resp, err := remoteClient.Get("http://daemonitor" + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s status=%d body=%s", path, resp.StatusCode, body)
		}
		if path == "/v1/health" && (!strings.Contains(string(body), health.HostID) || !strings.Contains(string(body), health.StorageID)) {
			t.Fatalf("remote health lost identity: %s", body)
		}
	}
	mutation, err := http.NewRequest(http.MethodPost, "http://daemonitor/v1/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.RoundTrip(mutation); err == nil {
		t.Fatal("remote mutation was forwarded")
	}
	after := waitStableCounts(t, db)
	if after != before {
		t.Fatalf("browsing changed lifecycle rows: before=%v after=%v", before, after)
	}

	stopBridge()
	again, err := local.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again.HostID != health.HostID || again.CoreInstanceID != health.CoreInstanceID || again.StorageID != health.StorageID {
		t.Fatalf("core identity changed after bridge disconnect: %+v", again)
	}
	stale, err := http.NewRequest(http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := transport.RoundTrip(stale); err == nil {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("disconnected bridge returned %d %s", resp.StatusCode, body)
	}

	bridgeCtx2, stopBridge2 := context.WithCancel(context.Background())
	defer stopBridge2()
	remote2 := &http.Client{Transport: Pair(bridgeCtx2, bridge.Get), Timeout: 3 * time.Second}
	resp, err := remote2.Get("http://daemonitor/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), health.HostID) || !strings.Contains(string(body), health.CoreInstanceID) || !strings.Contains(string(body), health.StorageID) {
		t.Fatalf("reconnect health=%d %s", resp.StatusCode, body)
	}
	reconnected, err := local.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if reconnected.HostID != health.HostID || reconnected.CoreInstanceID != health.CoreInstanceID || reconnected.StorageID != health.StorageID {
		t.Fatalf("core identity changed after reconnect: %+v", reconnected)
	}
}

func TestBridgeForwardsCoreClockUnchanged(t *testing.T) {
	const body = `{"create_time_ms":4102444800000,"first_observed_ms":4102444805000,"last_observed_ms":4102444810000,"disappearance_detected_at_ms":4102444815000,"exit_time_ms":null}`
	var out bytes.Buffer
	in := strings.NewReader("{\"version\":1,\"id\":\"clock\",\"method\":\"GET\",\"path\":\"/v1/lifecycle\"}\n")
	if err := Serve(context.Background(), in, &out, func(context.Context, string, string) (int, []byte, error) {
		return 200, []byte(body), nil
	}); err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 || resp.Body != body {
		t.Fatalf("bridge rewrote the core clock: status=%d body=%s", resp.Status, resp.Body)
	}
}

type storageCounts struct{ events, instances int }

func waitStableCounts(t *testing.T, path string) storageCounts {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var prev storageCounts
	seen := false
	for {
		got, err := tableCounts(path)
		if err != nil {
			t.Fatal(err)
		}
		if seen && got == prev {
			return got
		}
		seen = true
		prev = got
		if time.Now().After(deadline) {
			t.Fatalf("lifecycle rows did not settle: %+v", got)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func tableCounts(path string) (storageCounts, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		return storageCounts{}, err
	}
	defer db.Close()
	var got storageCounts
	err = db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM process_events),
		(SELECT COUNT(*) FROM process_instances)`).Scan(&got.events, &got.instances)
	return got, err
}
