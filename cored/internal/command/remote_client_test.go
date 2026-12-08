package command

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestHostRejectsAnExplicitSocketAndObserve(t *testing.T) {
	if _, err := ParseArgs([]string{"--host", "linux-dev", "--socket", "/tmp/x.sock", "ps"}); err == nil || !strings.Contains(err.Error(), "--socket") {
		t.Fatalf("conflict: %v", err)
	}
	opts, err := ParseArgs([]string{"--host", "linux-dev", "ps", "--format", "json"})
	if err != nil || opts.Host != "linux-dev" || opts.SocketExplicit {
		t.Fatalf("opts=%+v err=%v", opts, err)
	}
	var stderr bytes.Buffer
	code := Run(context.Background(), Options{Host: "linux-dev", Args: []string{"observe"}, PollInterval: time.Second, Output: "plain", Socket: "/unused"}, ioDiscard{}, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "observe is not available") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
