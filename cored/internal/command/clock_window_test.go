package command

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

const clockCoreNow int64 = 4_102_444_800_000

type clockCore struct {
	failFirstHealth bool
	healths         int
	since           map[string]string
}

func (c *clockCore) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == "/v1/health" {
		c.healths++
		if c.failFirstHealth && c.healths == 1 {
			return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("down")), Request: r}, nil
		}
		return clockResponse(`{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}`)
	}
	if since := r.URL.Query().Get("since_ms"); since != "" {
		if c.since == nil {
			c.since = map[string]string{}
		}
		c.since[r.URL.Path] = since
	}
	body := `{}`
	switch r.URL.Path {
	case "/v1/processes/history":
		body = `{"processes":[]}`
	case "/v1/events":
		body = `{"events":[]}`
	case "/v1/builds":
		body = `{"count":0,"builds":[]}`
	}
	return clockResponse(body)
}

func clockResponse(body string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func runClockCommand(t *testing.T, bind, failHealth bool, since time.Duration, args ...string) *clockCore {
	t.Helper()
	core := &clockCore{failFirstHealth: failHealth}
	c := client.New("ssh:lab")
	c.HTTP = &http.Client{Transport: core}
	if bind {
		if err := c.Bind(model.Health{HostID: "host-a", CoreInstanceID: "core-1", StorageID: "store-1"}, ""); err != nil {
			t.Fatal(err)
		}
	}
	opts := Options{Args: args, Output: "plain", Since: since, presetClient: c}
	if args[0] == "export" {
		opts.OutputPath = filepath.Join(t.TempDir(), "telemetry.jsonl")
	}
	var stdout, stderr bytes.Buffer
	if code := Run(context.Background(), opts, &stdout, &stderr); code != 0 {
		t.Fatalf("%s exit %d: %s", args[0], code, stderr.String())
	}
	return core
}

func TestCommandWindowsUseTheCoreClock(t *testing.T) {
	want := strconv.FormatInt(clockCoreNow-15*60*1000, 10)
	for _, tc := range []struct {
		args  []string
		since time.Duration
		paths []string
	}{
		{[]string{"metrics"}, 0, []string{"/v1/processes/history"}},
		{[]string{"events"}, 0, []string{"/v1/events"}},
		{[]string{"export"}, 0, []string{"/v1/processes/history", "/v1/events"}},
		{[]string{"builds"}, 15 * time.Minute, []string{"/v1/builds"}},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			core := runClockCommand(t, true, false, tc.since, tc.args...)
			for _, path := range tc.paths {
				if core.since[path] != want {
					t.Fatalf("%s since_ms=%s want %s", path, core.since[path], want)
				}
			}
		})
	}
}

func TestCommandWindowsKeepTheClientClockWhenHealthFails(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		since time.Duration
		path  string
	}{
		{[]string{"metrics"}, 0, "/v1/processes/history"},
		{[]string{"events"}, 0, "/v1/events"},
		{[]string{"export"}, 0, "/v1/processes/history"},
		{[]string{"builds"}, 15 * time.Minute, "/v1/builds"},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			before := time.Now().Add(-15 * time.Minute).UnixMilli()
			core := runClockCommand(t, false, true, tc.since, tc.args...)
			after := time.Now().Add(-15 * time.Minute).UnixMilli()
			got, err := strconv.ParseInt(core.since[tc.path], 10, 64)
			if err != nil || got < before || got > after {
				t.Fatalf("%s since_ms=%s want %d..%d", tc.path, core.since[tc.path], before, after)
			}
			if got == clockCoreNow-15*60*1000 {
				t.Fatal("health failure still used the core clock")
			}
		})
	}
}
