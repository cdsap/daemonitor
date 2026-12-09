package logs

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

// KotlinEventKind is a compile boundary from a Kotlin daemon JUL log.
type KotlinEventKind string

const (
	KotlinCompileStart KotlinEventKind = "compile_start"
	KotlinCompileDone  KotlinEventKind = "compile_done"
)

// KotlinEvent is one parsed Kotlin daemon log line. Args stay on the original
// line; callers redact before retention.
type KotlinEvent struct {
	Kind        KotlinEventKind
	TimestampMs int64
	Result      *int
}

var kotlinLogPathRE = regexp.MustCompile(`(?:^|\s)-Dkotlin\.daemon\.log\.path=(?:"([^"]*)"|'([^']*)'|([^\s"']+))`)
var kotlinJULRE = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}) (\d{2}:\d{2}:\d{2}\.\d{3}) \[[^\]]+\] [A-Za-z]+: (.*)$`)

// ParseKotlinLine reads the JUL format written by KotlinCompileDaemon.setupLogging.
// A compilation starts at "Starting compilation with args:" and ends at
// "Done with result <integer>". Result 0 is success. Every other line is ignored.
func ParseKotlinLine(line string) (KotlinEvent, bool) {
	m := kotlinJULRE.FindStringSubmatch(strings.TrimRight(line, "\r"))
	if m == nil {
		return KotlinEvent{}, false
	}
	ts, err := time.ParseInLocation("2006-01-02 15:04:05.000", m[1]+" "+m[2], time.Local)
	if err != nil {
		return KotlinEvent{}, false
	}
	msg := m[3]
	switch {
	case strings.HasPrefix(msg, "Starting compilation with args:"):
		return KotlinEvent{Kind: KotlinCompileStart, TimestampMs: ts.UnixMilli()}, true
	case strings.HasPrefix(msg, "Done with result "):
		code, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(msg, "Done with result ")))
		if err != nil {
			return KotlinEvent{}, false
		}
		return KotlinEvent{Kind: KotlinCompileDone, TimestampMs: ts.UnixMilli(), Result: &code}, true
	default:
		return KotlinEvent{}, false
	}
}

// KotlinDaemonLogPath returns the -Dkotlin.daemon.log.path value, if the command names one.
func KotlinDaemonLogPath(commandLine string) (string, bool) {
	m := kotlinLogPathRE.FindStringSubmatch(commandLine)
	if m == nil {
		return "", false
	}
	for _, part := range m[1:] {
		if part != "" {
			return part, true
		}
	}
	return "", false
}

// KotlinPathKind is what a log-path value points at.
type KotlinPathKind int

const (
	KotlinPathMissing KotlinPathKind = iota
	KotlinPathFile
	KotlinPathDir
)

// KotlinPathInfo is the filesystem view AssignKotlinDaemonLogs needs.
type KotlinPathInfo struct {
	Kind  KotlinPathKind
	Files []string
}

// AssignKotlinDaemonLogs maps each live KOTLIN_DAEMON to the log files its command
// line names. A path named by more than one live daemon is left unassigned. Daemons
// without -Dkotlin.daemon.log.path are skipped, including the default temp-directory logs.
func AssignKotlinDaemonLogs(processes []model.Process, inspect func(path string) KotlinPathInfo) map[int64][]string {
	type claim struct {
		pid  int64
		info KotlinPathInfo
	}
	byPath := map[string][]claim{}
	order := make([]string, 0)
	for _, p := range processes {
		if p.Type != "KOTLIN_DAEMON" {
			continue
		}
		raw, ok := KotlinDaemonLogPath(p.CommandLine)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		path := raw
		if _, seen := byPath[path]; !seen {
			order = append(order, path)
		}
		byPath[path] = append(byPath[path], claim{pid: int64(p.PID), info: inspect(path)})
	}
	out := map[int64][]string{}
	for _, path := range order {
		claims := byPath[path]
		if len(claims) != 1 {
			continue
		}
		c := claims[0]
		switch c.info.Kind {
		case KotlinPathFile:
			out[c.pid] = append(out[c.pid], path)
		case KotlinPathDir:
			out[c.pid] = append(out[c.pid], c.info.Files...)
		}
	}
	return out
}
