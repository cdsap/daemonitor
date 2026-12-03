package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/command"
	"github.com/cdsap/daemonitor/cored/internal/ipctest"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
)

func TestConfiguredRuntimeAndSharedVersion(t *testing.T) {
	cfg := runtimeconfig.Default()
	cfg.SocketPath = ipctest.TempEndpoint(t, "config")
	cfg.DBPath = filepath.Join(t.TempDir(), "core.sqlite")
	cfg.GradleUserHome = t.TempDir()
	cfg.Cadences.ProcessOS = 350 * time.Millisecond
	cfg.Cadences.JVMHeapGC = 3 * time.Second
	cfg.Cadences.JVMJITCodeCache = 7 * time.Second
	cfg.JVMProbeBudget = 100 * time.Millisecond
	cfg.Retention = time.Hour
	originalVersion := buildinfo.Version
	buildinfo.Version = "test-release"
	defer func() { buildinfo.Version = originalVersion }()
	srv, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Run did not stop")
		}
	})
	c := client.New(cfg.SocketPath)
	defer c.HTTP.CloseIdleConnections()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h, err := c.Health(ctx)
		if err == nil {
			if h.Version != "test-release" || h.DBPath != cfg.DBPath || h.RetentionMs != time.Hour.Milliseconds() {
				t.Fatalf("health=%+v", h)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var stdout, stderr bytes.Buffer
	if code := command.Run(ctx, command.Options{Version: true}, &stdout, &stderr); code != 0 || stdout.String() != "test-release\n" {
		t.Fatalf("CLI version: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	response, err := c.HTTP.Get("http://daemonitor/v1/self")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var metrics model.SelfMetrics
	if err := json.NewDecoder(response.Body).Decode(&metrics); err != nil {
		t.Fatal(err)
	}
	if metrics.Cadences.ProcessOSMs != 350 || metrics.Cadences.JVMHeapGCMs != 3000 || metrics.Cadences.JVMJITCodeCacheMs != 7000 || metrics.JVMProbeBudgetMs != 100 {
		t.Fatalf("metrics=%+v", metrics)
	}
}

func TestInvalidConfigurationDoesNotCreateDatabase(t *testing.T) {
	cfg := runtimeconfig.Default()
	cfg.DBPath = filepath.Join(t.TempDir(), "not-created", "core.sqlite")
	cfg.JVMProbeBudget = 0
	if _, err := app.New(cfg); err == nil {
		t.Fatal("expected validation error")
	}
	if _, err := os.Stat(filepath.Dir(cfg.DBPath)); !os.IsNotExist(err) {
		t.Fatalf("validation acquired storage: %v", err)
	}
}

func TestListenFailureClosesStorage(t *testing.T) {
	cfg := runtimeconfig.Default()
	cfg.DBPath = filepath.Join(t.TempDir(), "core.sqlite")
	// A nonempty directory cannot be removed as a stale Unix socket or used
	// as a named pipe. An empty directory would be removed by the listener.
	cfg.SocketPath = t.TempDir()
	if err := os.WriteFile(filepath.Join(cfg.SocketPath, "keep"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	srv, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Run(ctx); err == nil {
		t.Fatal("expected listen failure")
	}
	if _, err := srv.Store.Count(); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("storage remained open: %v", err)
	}
}
