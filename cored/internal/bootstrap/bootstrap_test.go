package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/ipctest"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
)

func TestConnectAutostartDisabled(t *testing.T) {
	sock := ipctest.TempEndpoint(t, "missing")
	_, err := Connect(context.Background(), Options{
		Socket:    sock,
		Autostart: false,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if !strings.Contains(msg, sock) || !strings.Contains(msg, "Recovery") {
		t.Fatalf("error should include socket and recovery: %s", msg)
	}
}

func TestFindCoredBinaryEmpty(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, _ = FindCoredBinary()
}

func TestCoredArgsPropagatesGradleUserHome(t *testing.T) {
	t.Setenv("GRADLE_USER_HOME", filepath.Join(t.TempDir(), "custom-gradle"))
	args := coredArgs("/tmp/core.sock", "/tmp/watcher.db")
	want := []string{
		"-socket", "/tmp/core.sock",
		"-db", "/tmp/watcher.db",
		"-retention", defaultRetention.String(),
		"-gradle-user-home", os.Getenv("GRADLE_USER_HOME"),
	}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args=%v want %v", args, want)
	}
}

func TestCoredArgsIncludesDefaultRetention(t *testing.T) {
	t.Setenv("GRADLE_USER_HOME", "")
	args := coredArgs("/tmp/core.sock", "/tmp/watcher.db")
	found := false
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-retention" {
			found = true
			if args[i+1] != defaultRetention.String() {
				t.Fatalf("retention=%q want %q", args[i+1], defaultRetention.String())
			}
		}
	}
	if !found {
		t.Fatalf("missing -retention in %v", args)
	}
}

func TestConnectToRunningServer(t *testing.T) {
	sock := ipctest.TempEndpoint(t, "boot")
	db := filepath.Join(t.TempDir(), "watcher.db")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := runtimeconfig.Default()
	cfg.SocketPath, cfg.DBPath, cfg.GradleUserHome = sock, db, t.TempDir()
	cfg.Cadences.ProcessOS, cfg.Retention = 200*time.Millisecond, time.Hour
	srv, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, err := Connect(context.Background(), Options{Socket: sock, Autostart: false, Wait: time.Second})
		if err == nil {
			h, herr := res.Client.Health(context.Background())
			if herr != nil {
				t.Fatal(herr)
			}
			if h.Status != "ok" {
				t.Fatalf("health=%+v", h)
			}
			cancel()
			return
		}
		select {
		case runErr := <-errCh:
			t.Fatalf("server exited early: %v", runErr)
		case <-time.After(50 * time.Millisecond):
		}
	}
	t.Fatal("server never became healthy")
}

func TestConnectWrapsErrorsAndUsesCustomStderr(t *testing.T) {
	sock := ipctest.TempEndpoint(t, "wrap")
	startErr := errors.New("boom")
	var stderr bytes.Buffer
	_, err := Connect(context.Background(), Options{
		Socket:    sock,
		Autostart: true, Transport: LocalTransport,
		FindBinary: func() (string, error) { return "/fake/daemonitor-cored", nil },
		StartCore:  func(string, string, string) error { return startErr },
		Stderr:     &stderr,
	})
	if !errors.Is(err, startErr) {
		t.Fatalf("expected wrapped start error, got %v", err)
	}
	if !strings.Contains(stderr.String(), "Starting daemonitor-cored") {
		t.Fatalf("expected custom stderr output, got %q", stderr.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Connect(ctx, Options{
		Socket:    sock,
		Autostart: true, Transport: LocalTransport,
		Wait:       time.Second,
		FindBinary: func() (string, error) { return "/fake/daemonitor-cored", nil },
		StartCore:  func(string, string, string) error { return nil },
		Stderr:     &stderr,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected wrapped context.Canceled, got %v", err)
	}
}

func TestConnectAutostartsConfiguredRuntime(t *testing.T) {
	cfg := runtimeconfig.Default()
	cfg.SocketPath = ipctest.TempEndpoint(t, "auto")
	cfg.DBPath = filepath.Join(t.TempDir(), "watcher.db")
	cfg.GradleUserHome = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	started := false
	t.Cleanup(func() {
		if !started {
			return
		}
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
	var stderr bytes.Buffer
	res, err := Connect(ctx, Options{
		Socket: cfg.SocketPath, DBPath: cfg.DBPath, Transport: LocalTransport, Autostart: true, Wait: time.Second,
		FindBinary: func() (string, error) { return "packaged-core", nil },
		StartCore: func(binary, socket, db string) error {
			if binary != "packaged-core" || socket != cfg.SocketPath || db != cfg.DBPath {
				t.Fatalf("start args=%q %q %q", binary, socket, db)
			}
			srv, err := app.New(cfg)
			if err != nil {
				return err
			}
			started = true
			go func() { done <- srv.Run(ctx) }()
			return nil
		},
		Stderr: &stderr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Started || res.Socket != cfg.SocketPath {
		t.Fatalf("result=%+v", res)
	}
	h, err := res.Client.Health(ctx)
	if err != nil || h.DBPath != cfg.DBPath {
		t.Fatalf("health=%+v err=%v", h, err)
	}
	res.Client.HTTP.CloseIdleConnections()
}

func TestForwardedAndUnknownConnectionsNeverAutostart(t *testing.T) {
	for _, transport := range []Transport{UnknownTransport, SSHTransport} {
		calls := 0
		_, err := Connect(context.Background(), Options{
			Socket: ipctest.TempEndpoint(t, "forwarded-missing"), Transport: transport, Autostart: true,
			FindBinary: func() (string, error) { calls++; return "core", nil },
			StartCore:  func(string, string, string) error { calls++; return nil },
		})
		if err == nil || calls != 0 {
			t.Fatalf("transport=%v calls=%d err=%v", transport, calls, err)
		}
	}
}
