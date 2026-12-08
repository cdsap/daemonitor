package remote

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSlowReadTimesOutAndDropsTheLateBody(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	transport := &FrameTransport{In: bufio.NewReader(reader), Out: io.Discard}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := transport.RoundTrip(req)
		errCh <- err
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("timeout err=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stalled read did not time out")
	}
	_, _ = writer.Write([]byte("{\"version\":1,\"id\":\"c1\",\"status\":200,\"body\":\"{\\\"host_id\\\":\\\"late\\\"}\"}\n"))
	late, err := http.NewRequest(http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := transport.RoundTrip(late)
	if err == nil {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("late body was delivered: %s", body)
	}
	if !strings.Contains(err.Error(), "closed") || strings.Contains(err.Error(), "late") {
		t.Fatalf("err=%v", err)
	}
}
