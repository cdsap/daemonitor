package logs

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

// KotlinLine is one newly read line from a daemon-owned Kotlin log.
type KotlinLine struct {
	PID  int64
	Line string
}

// KotlinWatcher tails logs named by -Dkotlin.daemon.log.path on live KOTLIN_DAEMON processes.
type KotlinWatcher struct {
	mu       sync.Mutex
	offsets  map[string]int64
	leftover map[string]string
}

func NewKotlinWatcher() *KotlinWatcher {
	return &KotlinWatcher{
		offsets:  map[string]int64{},
		leftover: map[string]string{},
	}
}

// Poll returns lines appended since the previous poll. Files that no longer belong
// to a single live daemon are forgotten.
func (w *KotlinWatcher) Poll(processes []model.Process) []KotlinLine {
	assigned := AssignKotlinDaemonLogs(processes, inspectKotlinPath)
	w.mu.Lock()
	defer w.mu.Unlock()
	keep := map[string]struct{}{}
	var out []KotlinLine
	for pid, files := range assigned {
		for _, path := range files {
			keep[path] = struct{}{}
			out = append(out, w.readNew(pid, path)...)
		}
	}
	for path := range w.offsets {
		if _, ok := keep[path]; !ok {
			delete(w.offsets, path)
			delete(w.leftover, path)
		}
	}
	return out
}

func (w *KotlinWatcher) readNew(pid int64, path string) []KotlinLine {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	offset := w.offsets[path]
	if info.Size() < offset {
		offset = 0
		w.leftover[path] = ""
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	w.offsets[path] = offset + int64(len(data))
	text := w.leftover[path] + string(data)
	parts := strings.Split(text, "\n")
	w.leftover[path] = strings.TrimRight(parts[len(parts)-1], "\r")
	var lines []KotlinLine
	for _, part := range parts[:len(parts)-1] {
		part = strings.TrimRight(part, "\r")
		if part == "" {
			continue
		}
		lines = append(lines, KotlinLine{PID: pid, Line: part})
	}
	return lines
}

func inspectKotlinPath(path string) KotlinPathInfo {
	info, err := os.Stat(path)
	if err != nil {
		return KotlinPathInfo{}
	}
	if !info.IsDir() {
		return KotlinPathInfo{Kind: KotlinPathFile}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return KotlinPathInfo{Kind: KotlinPathDir}
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "kotlin-daemon") && strings.HasSuffix(name, ".log") {
			files = append(files, filepath.Join(path, name))
		}
	}
	return KotlinPathInfo{Kind: KotlinPathDir, Files: files}
}
