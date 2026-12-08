package remote

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestAllowlistRejectsMutationsAndBypasses(t *testing.T) {
	allowed := []string{
		"/v1/health",
		"/v1/capabilities",
		"/v1/host",
		"/v1/processes",
		"/v1/processes/history?since_ms=1&limit=10",
		"/v1/processes/jvm-flags?pid=7",
		"/v1/events?since_ms=0&limit=10",
		"/v1/lifecycle?schema_version=1&host_id=h&since_ms=1&until_ms=2&limit=1",
		"/v1/diagnostics?schema_version=1&host_id=h&pid=7&create_time_ms=1&since_ms=1&until_ms=2&limit=1",
		"/v1/daemon-logs",
		"/v1/daemon-logs/42/tail",
		"/v1/builds?limit=10",
		"/v1/sessions",
		"/v1/sessions/build-1",
	}
	for _, path := range allowed {
		if err := Allow("GET", path); err != nil {
			t.Errorf("GET %s: %v", path, err)
		}
	}
	denied := []struct{ method, path string }{
		{"POST", "/v1/health"},
		{"DELETE", "/v1/processes"},
		{"GET", "/v1/sessions/open"},
		{"POST", "/v1/sessions"},
		{"POST", "/v1/observation-sessions/open"},
		{"GET", "/v1/sessions/build-1/close"},
		{"GET", "/v1/unknown"},
		{"GET", "/v1/processes/history/../sessions"},
		{"GET", "/v1/%2e%2e/sessions"},
		{"GET", `/v1/health\../sessions`},
		{"GET", "http://evil/v1/health"},
		{"GET", "/v1/daemon-logs/nope/tail"},
		{"GET", "/v1/processes?limit=99999"},
		{"GET", "/v1/health?limit=0"},
	}
	for _, tc := range denied {
		if err := Allow(tc.method, tc.path); err == nil {
			t.Errorf("%s %s was allowed", tc.method, tc.path)
		}
	}
}

func TestHandleDoesNotCallCoreForDeniedRequest(t *testing.T) {
	called := false
	resp := Handle(context.Background(), Request{Version: 1, ID: "1", Method: "POST", Path: "/v1/sessions"}, func(context.Context, string, string) (int, []byte, error) {
		called = true
		return 200, []byte("secret"), nil
	})
	if called || resp.Status != 403 || strings.Contains(resp.Body, "secret") {
		t.Fatalf("resp=%+v called=%v", resp, called)
	}
}

func TestOpenSSHArgsRejectInjection(t *testing.T) {
	args, err := OpenSSHArgs("build-host.example")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, "\x00")
	if strings.Contains(joined, "StrictHostKeyChecking=no") || args[0] != "ssh" || args[len(args)-2] != "daemonitor-cored" || args[len(args)-1] != "remote-bridge" {
		t.Fatalf("args=%q", args)
	}
	for _, alias := range []string{"", "-oProxyCommand=id", "host;rm", "host|id", "host name", "host\n", "../x"} {
		if _, err := OpenSSHArgs(alias); err == nil {
			t.Fatalf("alias %q was accepted", alias)
		}
	}
}

func TestServeStopsOnEOFAndDoesNotCallCoreForDeniedFrame(t *testing.T) {
	called := false
	var out bytes.Buffer
	in := strings.NewReader("{\"version\":1,\"id\":\"x\",\"method\":\"POST\",\"path\":\"/v1/sessions\"}\n")
	err := Serve(context.Background(), in, &out, func(context.Context, string, string) (int, []byte, error) {
		called = true
		return 200, []byte("secret"), nil
	})
	if err != nil || called || !strings.Contains(out.String(), `"status":403`) || strings.Contains(out.String(), "secret") {
		t.Fatalf("out=%s called=%v err=%v", out.String(), called, err)
	}
}

func TestReadFrameRejectsTrailingData(t *testing.T) {
	if _, err := ReadFrame([]byte(`{"version":1,"id":"a","method":"GET","path":"/v1/health"}{"extra":true}`)); err == nil {
		t.Fatal("trailing frame was accepted")
	}
	req, err := ReadFrame([]byte(`{"version":1,"id":"a","method":"GET","path":"/v1/health"}`))
	if err != nil || req.Path != "/v1/health" {
		t.Fatalf("req=%+v err=%v", req, err)
	}
}
