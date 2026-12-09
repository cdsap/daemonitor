package builds

import (
	"fmt"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
)

const kotlinSnippetLimit = 4000

// KotlinWindows pairs one compilation start with the following done line.
// A second start before that done line makes the open compilation ambiguous and
// drops it instead of guessing which result belongs to which start.
type KotlinWindows struct {
	open map[int64]*kotlinCompile
}

type kotlinCompile struct {
	startMs   int64
	startLine string
	poisoned  bool
}

func NewKotlinWindows() *KotlinWindows {
	return &KotlinWindows{open: map[int64]*kotlinCompile{}}
}

// OnLine returns a finished compilation when a single start is closed by a result.
func (w *KotlinWindows) OnLine(pid int64, line string) []Build {
	ev, ok := logs.ParseKotlinLine(line)
	if !ok {
		return nil
	}
	state := w.open[pid]
	switch ev.Kind {
	case logs.KotlinCompileStart:
		if state != nil {
			state.poisoned = true
			return nil
		}
		w.open[pid] = &kotlinCompile{startMs: ev.TimestampMs, startLine: line}
		return nil
	case logs.KotlinCompileDone:
		if state == nil || state.poisoned || ev.Result == nil {
			delete(w.open, pid)
			return nil
		}
		delete(w.open, pid)
		status := StatusFailed
		if *ev.Result == 0 {
			status = StatusSuccess
		}
		end := ev.TimestampMs
		duration := float64(end-state.startMs) / 1000
		return []Build{{
			BuildID:         fmt.Sprintf("kotlin:%d:%d", pid, state.startMs),
			DaemonPID:       pid,
			StartTimeMs:     state.startMs,
			EndTimeMs:       &end,
			DurationSeconds: &duration,
			InferredSource:  SourceUnknown,
			FinalStatus:     status,
			LogSnippet:      kotlinSnippet(state.startLine, line),
			Tool:            ToolKotlin,
		}}
	default:
		return nil
	}
}

// CloseAbsent ends a single open compilation when its daemon leaves the snapshot.
func (w *KotlinWindows) CloseAbsent(active map[int64]struct{}) []Build {
	var out []Build
	for pid, state := range w.open {
		if _, ok := active[pid]; ok {
			continue
		}
		delete(w.open, pid)
		if state.poisoned {
			continue
		}
		end := state.startMs
		duration := 0.0
		out = append(out, Build{
			BuildID:         fmt.Sprintf("kotlin:%d:%d", pid, state.startMs),
			DaemonPID:       pid,
			StartTimeMs:     state.startMs,
			EndTimeMs:       &end,
			DurationSeconds: &duration,
			InferredSource:  SourceUnknown,
			FinalStatus:     StatusInterrupted,
			LogSnippet:      kotlinSnippet(state.startLine),
			Tool:            ToolKotlin,
		})
	}
	return out
}

func kotlinSnippet(lines ...string) string {
	redacted := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		redacted = append(redacted, redaction.RedactLogLine(line))
	}
	text := strings.Join(redacted, "\n")
	if len(text) > kotlinSnippetLimit {
		return text[:kotlinSnippetLimit]
	}
	return text
}
