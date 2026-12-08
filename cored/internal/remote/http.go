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
// and it does not retry a failed read.
type FrameTransport struct {
	In  *bufio.Reader
	Out io.Writer
	mu  sync.Mutex
	seq int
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
	t.seq++
	id := fmt.Sprintf("c%d", t.seq)
	line, err := json.Marshal(Request{Version: frameVersion, ID: id, Method: req.Method, Path: path})
	if err != nil {
		return nil, err
	}
	if _, err := t.Out.Write(append(line, '\n')); err != nil {
		return nil, fmt.Errorf("remote bridge write failed")
	}
	raw, err := t.In.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("remote bridge closed")
	}
	var frame Response
	if err := json.Unmarshal(raw, &frame); err != nil || frame.ID != id {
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
