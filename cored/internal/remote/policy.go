package remote

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	frameVersion  = 1
	MaxFrameBytes = 1 << 20
	maxLimit      = 5000
)

// Allow reports whether a remote bridge may forward this request to the local core.
// The path must already be the origin-form path, without a scheme or host.
func Allow(method, rawPath string) error {
	if method != "GET" {
		return fmt.Errorf("method %q is not allowed", method)
	}
	if rawPath == "" || len(rawPath) > 2048 || strings.ContainsAny(rawPath, "\\\x00") || strings.Contains(rawPath, "%") {
		return fmt.Errorf("path is not allowed")
	}
	parsed, err := url.ParseRequestURI(rawPath)
	if err != nil || parsed.Host != "" || parsed.Fragment != "" || !strings.HasPrefix(parsed.Path, "/") {
		return fmt.Errorf("path is not allowed")
	}
	if parsed.Path != pathClean(parsed.Path) {
		return fmt.Errorf("path is not allowed")
	}
	if !allowedPath(parsed.Path) {
		return fmt.Errorf("path %q is not allowed", parsed.Path)
	}
	if raw := parsed.Query().Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxLimit {
			return fmt.Errorf("limit must be 1..%d", maxLimit)
		}
	}
	return nil
}

func allowedPath(path string) bool {
	switch path {
	case "/v1/health", "/v1/capabilities", "/v1/host", "/v1/processes",
		"/v1/processes/history", "/v1/processes/jvm-flags", "/v1/events",
		"/v1/lifecycle", "/v1/diagnostics", "/v1/daemon-logs", "/v1/builds", "/v1/sessions":
		return true
	}
	if rest, ok := strings.CutPrefix(path, "/v1/daemon-logs/"); ok {
		pid, tail, found := strings.Cut(rest, "/")
		return found && tail == "tail" && pid != "" && pid != "." && pid != ".." && allDigits(pid)
	}
	if rest, ok := strings.CutPrefix(path, "/v1/sessions/"); ok {
		if rest == "" || strings.Contains(rest, "/") || rest == "." || rest == ".." || rest == "open" || rest == "close" {
			return false
		}
		return true
	}
	return false
}

func pathClean(path string) string {
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			return ""
		default:
			out = append(out, part)
		}
	}
	return "/" + strings.Join(out, "/")
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
