package remote

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/ipctest"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
)

func TestConcurrentLocalAndBridgeReadsKeepIdentity(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "r5-concurrent")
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
	bridge := client.New(socket)
	if err := bridge.Bind(health, db); err != nil {
		t.Fatal(err)
	}
	bridgeCtx, stopBridge := context.WithCancel(context.Background())
	defer stopBridge()
	remoteClient := &http.Client{Transport: Pair(bridgeCtx, bridge.Get), Timeout: 3 * time.Second}

	var wg sync.WaitGroup
	wg.Add(2)
	var localAgain model.Health
	var localErr error
	var remoteBody string
	var remoteCode int
	var remoteErr error
	go func() {
		defer wg.Done()
		localAgain, localErr = local.Health(context.Background())
	}()
	go func() {
		defer wg.Done()
		resp, err := remoteClient.Get("http://daemonitor/v1/health")
		remoteErr = err
		if err != nil {
			return
		}
		defer resp.Body.Close()
		remoteCode = resp.StatusCode
		body, _ := io.ReadAll(resp.Body)
		remoteBody = string(body)
	}()
	wg.Wait()
	if localErr != nil || remoteErr != nil {
		t.Fatalf("local=%v remote=%v", localErr, remoteErr)
	}
	if remoteCode != 200 || localAgain.HostID != health.HostID || localAgain.CoreInstanceID != health.CoreInstanceID || localAgain.StorageID != health.StorageID {
		t.Fatalf("local identity changed: %+v", localAgain)
	}
	for _, id := range []string{health.HostID, health.CoreInstanceID, health.StorageID} {
		if !strings.Contains(remoteBody, id) {
			t.Fatalf("bridge lost %s in %s", id, remoteBody)
		}
	}
	if after := waitStableCounts(t, db); after != before {
		t.Fatalf("concurrent reads changed lifecycle rows: before=%v after=%v", before, after)
	}
}
