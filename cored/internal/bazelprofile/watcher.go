package bazelprofile

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
)

const maxLogTailBytes = 256 * 1024

type fingerprint struct{ profile, log os.FileInfo }

func sameFile(a, b os.FileInfo) bool {
	return a == nil && b == nil || a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime() == b.ModTime()
}
func (a fingerprint) equal(b fingerprint) bool {
	return sameFile(a.profile, b.profile) && sameFile(a.log, b.log)
}
func stat(path string) os.FileInfo {
	i, err := os.Stat(path)
	if err != nil || !i.Mode().IsRegular() {
		return nil
	}
	return i
}
func signature(path string) fingerprint {
	return fingerprint{stat(path), stat(filepath.Join(filepath.Dir(path), "command.log"))}
}

type tracked struct {
	attempted fingerprint
	pending   chan builds.Build
}

// Watcher is owned by the service refresh loop. At most one bounded parse per
// output base runs asynchronously; Poll never waits for decompression or JSON.
type Watcher struct {
	files map[string]*tracked
	read  func(string) (builds.Build, error)
}

func NewWatcher() *Watcher {
	return &Watcher{files: map[string]*tracked{}, read: readProfile}
}

func (w *Watcher) Poll(ctx context.Context, processes []model.Process) []builds.Build {
	var out []builds.Build
	for _, file := range w.files {
		if file.pending == nil {
			continue
		}
		select {
		case r := <-file.pending:
			file.pending = nil
			if r.BuildID != "" {
				out = append(out, r)
			}
		default:
		}
	}
	active := map[string]bool{}
	for _, p := range processes {
		if ctx.Err() != nil {
			break
		}
		if p.Type != "BAZEL_SERVER" {
			continue
		}
		base := p.BazelOutputBase
		if !filepath.IsAbs(base) {
			continue
		}
		path := filepath.Join(base, "command.profile.gz")
		active[path] = true
		sig := signature(path)
		file := w.files[path]
		if file == nil {
			file = &tracked{}
			w.files[path] = file
		}
		if sig.profile == nil || sig.equal(file.attempted) || file.pending != nil {
			continue
		}
		file.attempted = sig
		ch := make(chan builds.Build, 1)
		file.pending = ch
		go func(p model.Process, path string, sig fingerprint) {
			b, err := w.read(path)
			// The first build can launch the server after the trace begins.
			if err == nil && b.EndTimeMs != nil && *b.EndTimeMs >= p.StartTimeMs {
				b.DaemonPID = int64(p.PID)
				if p.ProjectPath != nil {
					b.ProjectPath = *p.ProjectPath
				}
				if p.WorkingDirectory != nil {
					b.WorkingDirectory = *p.WorkingDirectory
				}
				if sig.log != nil {
					b.FinalStatus, b.LogSnippet = completionOutcome(filepath.Join(filepath.Dir(path), "command.log"), b.BuildID)
				}
				if sig.equal(signature(path)) {
					// Keep a validated result even if a later invocation replaces
					// the source before the next Poll drains this channel.
					ch <- b
					return
				}
			}
			ch <- builds.Build{}
		}(p, path, sig)
	}
	for path, file := range w.files {
		if !active[path] && file.pending == nil {
			delete(w.files, path)
		}
	}
	return out
}

// Completion lines are trustworthy only when command.log identifies this exact
// invocation. An old log or a new command must never supply a fabricated result.
func completionOutcome(path, id string) (builds.FinalStatus, string) {
	f, err := os.Open(path)
	if err != nil {
		return builds.StatusCompletedNoOutcome, ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return builds.StatusCompletedNoOutcome, ""
	}
	// Include the preceding byte so a tail starting at a line boundary keeps
	// that whole line. Otherwise discard the partial line, including any secret
	// whose option prefix fell outside the window needed by redaction.
	from := max(int64(0), info.Size()-maxLogTailBytes-1)
	data, err := io.ReadAll(io.NewSectionReader(f, from, info.Size()-from))
	if err != nil {
		return builds.StatusCompletedNoOutcome, ""
	}
	if from > 0 {
		at := strings.IndexByte(string(data), '\n')
		if at < 0 {
			return builds.StatusCompletedNoOutcome, ""
		}
		data = data[at+1:]
	}
	matched := false
	status := builds.StatusCompletedNoOutcome
	var lines []string
	chars := 0
	limit := builds.DefaultLogSnippetLimit
	for _, line := range strings.Split(string(data), "\n") {
		if at := strings.Index(line, "Invocation ID: "); at >= 0 {
			matched = strings.TrimSpace(line[at+len("Invocation ID: "):]) == id
			status = builds.StatusCompletedNoOutcome
			lines = nil
			chars = 0
			continue
		}
		if !matched {
			continue
		}
		if strings.HasPrefix(line, "INFO: Build completed successfully") {
			status = builds.StatusSuccess
		}
		if strings.Contains(line, "Build did NOT complete successfully") || strings.Contains(line, "Build completed, ") && strings.Contains(line, "FAILED") {
			status = builds.StatusFailed
		}
		if line == "" || len(line) > limit.Chars {
			continue
		}
		line = redaction.RedactLogLine(line)
		lines = append(lines, line)
		chars += len(line) + 1
		for len(lines) > limit.Lines || chars > limit.Chars+1 {
			chars -= len(lines[0]) + 1
			lines = lines[1:]
		}
	}
	if status == builds.StatusFailed {
		return status, strings.Join(lines, "\n")
	}
	return status, ""
}
