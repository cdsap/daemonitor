package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// FrameTransport speaks one bridge frame per HTTP GET. It never opens a local socket
// and it does not retry a failed or canceled read.
type FrameTransport struct {
	In   *bufio.Reader
	Out  io.Writer
	mu   sync.Mutex
	seq  int
	dead bool
}

func (t *FrameTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("remote request is missing")
	}
	path := req.URL.RequestURI()
	if err := Allow(req.Method, path); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dead {
		return nil, fmt.Errorf("remote bridge closed")
	}
	if err := req.Context().Err(); err != nil {
		t.dead = true
		return nil, err
	}
	t.seq++
	id := fmt.Sprintf("c%d", t.seq)
	line, err := json.Marshal(Request{Version: frameVersion, ID: id, Method: req.Method, Path: path})
	if err != nil {
		return nil, err
	}
	if _, err := t.Out.Write(append(line, '\n')); err != nil {
		t.dead = true
		return nil, fmt.Errorf("remote bridge write failed")
	}
	type readResult struct {
		raw []byte
		err error
	}
	done := make(chan readResult, 1)
	go func() {
		raw, err := t.In.ReadBytes('\n')
		done <- readResult{raw, err}
	}()
	var raw []byte
	select {
	case <-req.Context().Done():
		t.dead = true
		return nil, req.Context().Err()
	case res := <-done:
		if res.err != nil {
			t.dead = true
			return nil, fmt.Errorf("remote bridge closed")
		}
		raw = res.raw
	}
	var frame Response
	if err := json.Unmarshal(raw, &frame); err != nil || frame.ID != id {
		t.dead = true
		return nil, fmt.Errorf("remote bridge response did not match the request")
	}
	body := frame.Body
	if frame.Error != "" && body == "" {
		body = frame.Error
	}
	status := frame.Status
	if status < 100 || status > 599 {
		status = http.StatusBadGateway
	}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d", status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// Pair runs the bridge on one end of two pipes and returns the client transport.
func Pair(ctx context.Context, do RoundTrip) *FrameTransport {
	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()
	go func() {
		_ = Serve(ctx, serverRead, serverWrite, do)
		_ = serverWrite.Close()
		_ = serverRead.Close()
	}()
	return &FrameTransport{In: bufio.NewReader(clientRead), Out: clientWrite}
}
