package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Request is one stdio frame from the SSH client to the remote bridge.
type Request struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Path    string `json:"path"`
}

// Response is one stdio frame from the bridge. Body is empty when the request is rejected.
type Response struct {
	Version   int    `json:"version"`
	ID        string `json:"id"`
	Status    int    `json:"status"`
	Error     string `json:"error,omitempty"`
	Body      string `json:"body,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// RoundTrip performs an already-allowed request against the local core.
type RoundTrip func(ctx context.Context, method, path string) (status int, body []byte, err error)

// Handle enforces the allowlist before RoundTrip. A denied request never calls it.
func Handle(ctx context.Context, req Request, do RoundTrip) Response {
	resp := Response{Version: frameVersion, ID: req.ID, Status: 400}
	if req.Version != frameVersion || req.ID == "" || len(req.ID) > 64 || strings.ContainsAny(req.ID, "\r\n") {
		resp.Error = "invalid frame"
		return resp
	}
	if err := Allow(req.Method, req.Path); err != nil {
		resp.Status = 403
		resp.Error = err.Error()
		return resp
	}
	if do == nil {
		resp.Status = 502
		resp.Error = "bridge is not connected"
		return resp
	}
	status, body, err := do(ctx, req.Method, req.Path)
	if err != nil {
		resp.Status = 502
		resp.Error = "local core request failed"
		return resp
	}
	if status < 100 || status > 599 {
		resp.Status = 502
		resp.Error = "local core status is invalid"
		return resp
	}
	resp.Status = status
	if len(body) > MaxFrameBytes {
		body = body[:MaxFrameBytes]
		resp.Truncated = true
	}
	resp.Body = string(body)
	return resp
}

// ReadFrame decodes one line. It rejects a line over the frame budget.
func ReadFrame(line []byte) (Request, error) {
	if len(line) == 0 || len(line) > MaxFrameBytes {
		return Request{}, fmt.Errorf("frame size is not allowed")
	}
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	var req Request
	if err := dec.Decode(&req); err != nil {
		return Request{}, fmt.Errorf("frame is malformed")
	}
	var extra any
	if err := dec.Decode(&extra); err == nil || err.Error() != "EOF" {
		return Request{}, fmt.Errorf("frame is malformed")
	}
	return req, nil
}
