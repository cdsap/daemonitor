package remote

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFrameTransportRejectsMutationsBeforeAWrite(t *testing.T) {
	var out strings.Builder
	transport := &FrameTransport{In: nil, Out: &out}
	req, err := http.NewRequest(http.MethodPost, "http://daemonitor/v1/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.RoundTrip(req); err == nil || out.Len() != 0 {
		t.Fatalf("err=%v written=%q", err, out.String())
	}
}

func TestFrameTransportReadsOneBridgeResponse(t *testing.T) {
	transport := Pair(context.Background(), func(context.Context, string, string) (int, []byte, error) {
		return 200, []byte(`{"status":"ok"}`), nil
	})
	req, err := http.NewRequest(http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("status=%d body=%s", resp.StatusCode, body)
	}
}

func TestFrameTransportDoesNotRetryAClosedBridge(t *testing.T) {
	transport := Pair(context.Background(), func(context.Context, string, string) (int, []byte, error) {
		return 200, []byte(`{"status":"ok"}`), nil
	})
	_ = transport.Out.(io.Closer).Close()
	req, err := http.NewRequest(http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transport.RoundTrip(req); err == nil {
		t.Fatal("closed bridge was retried into a success")
	}
	if _, err := transport.RoundTrip(req); err == nil {
		t.Fatal("second read retried the closed bridge")
	}
}
