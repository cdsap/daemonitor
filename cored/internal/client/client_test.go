package client_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/app"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/ipctest"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

type recordingTransport struct {
	request *http.Request
}

func (t *recordingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.request = r
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"count":0,"builds":[]}`)),
		Header:     make(http.Header),
		Request:    r,
	}, nil
}

func TestBuildsForDaemonRequestsPIDAndStartTime(t *testing.T) {
	transport := &recordingTransport{}
	c := &client.Client{HTTP: &http.Client{Transport: transport}}
	if _, err := c.BuildsForDaemon(context.Background(), 9, 200, 20); err != nil {
		t.Fatal(err)
	}
	query := transport.request.URL.Query()
	if query.Get("pid") != "9" || query.Get("start_time_ms") != "200" || query.Get("limit") != "20" {
		t.Fatalf("query=%v", query)
	}
}

func TestBuildsFilteredSendsCoreSideQuery(t *testing.T) {
	var got *http.Request
	c := client.New("unused")
	c.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		got = req
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"count":0,"builds":[]}`)),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}

	if _, err := c.BuildsFiltered(context.Background(), client.BuildQuery{
		Limit: 25, PID: 42, Project: "/work/demo", Status: "FAILED",
	}); err != nil {
		t.Fatal(err)
	}
	if got == nil || got.URL.Path != "/v1/builds" {
		t.Fatalf("request=%v", got)
	}
	q := got.URL.Query()
	if q.Get("limit") != "25" || q.Get("pid") != "42" || q.Get("project") != "/work/demo" || q.Get("status") != "FAILED" {
		t.Fatalf("query=%v", q)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCloseSessionAllowsRollupBeyondSnapshotTimeout(t *testing.T) {
	c := client.New("unused")
	c.HTTP.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(3200 * time.Millisecond):
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
				Body: io.NopCloser(strings.NewReader(`{"session_id":"long-session"}`))}, nil
		}
	})
	summary, err := c.CloseSession(context.Background(), "long-session", sessions.BuildSessionCloseRequest{Outcome: "success"})
	if err != nil || summary.SessionID != "long-session" {
		t.Fatalf("valid slow rollup failed: summary=%+v error=%v", summary, err)
	}
	if c.HTTP.Timeout != 3*time.Second {
		t.Fatalf("close changed the snapshot client timeout: %s", c.HTTP.Timeout)
	}
}

func TestCloseSessionPreservesEarlierCancellationAndBoundedFinalization(t *testing.T) {
	for _, callerCanceled := range []bool{false, true} {
		t.Run(fmt.Sprint(callerCanceled), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if callerCanceled {
				cancel()
			}
			c := client.New("unused")
			c.HTTP.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				deadline, ok := req.Context().Deadline()
				if !ok || time.Until(deadline) > 5*time.Second {
					t.Error("session close lacks the existing bounded finalization deadline")
				}
				if callerCanceled {
					return nil, req.Context().Err()
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
					Body: io.NopCloser(strings.NewReader(`{"session_id":"bounded"}`))}, nil
			})
			_, err := c.CloseSession(ctx, "bounded", sessions.BuildSessionCloseRequest{})
			if callerCanceled && !errors.Is(err, context.Canceled) {
				t.Fatalf("lost caller cancellation: %v", err)
			}
			if !callerCanceled && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCloseSessionHonorsShorterCallerDeadline(t *testing.T) {
	c := client.New("unused")
	c.HTTP.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.CloseSession(ctx, "bounded", sessions.BuildSessionCloseRequest{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lost caller deadline: %v", err)
	}
}

func TestClientProcessesAgainstLiveServer(t *testing.T) {
	socket := ipctest.TempEndpoint(t, "cli")
	db := filepath.Join(t.TempDir(), "watcher.db")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := runtimeconfig.Default()
	cfg.SocketPath, cfg.DBPath, cfg.GradleUserHome = socket, db, t.TempDir()
	cfg.Cadences.ProcessOS, cfg.Retention = 200*time.Millisecond, time.Hour
	srv, err := app.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Run(ctx) }()

	c := client.New(socket)
	deadline := time.Now().Add(5 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		snap, err := c.Processes(context.Background())
		if err == nil {
			if snap.Processes == nil {
				t.Fatal("expected non-nil processes slice")
			}
			h, err := c.Health(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if h.Status != "ok" {
				t.Fatalf("health=%+v", h)
			}
			cancel()
			return
		}
		last = err
		select {
		case runErr := <-errCh:
			t.Fatalf("server exited early: %v", runErr)
		case <-time.After(50 * time.Millisecond):
		}
	}
	t.Fatalf("never connected: %v", last)
}
