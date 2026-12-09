package logs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestKotlinWatcherReadsAppendedLinesOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kotlin-daemon.log")
	if err := os.WriteFile(path, []byte("2026-12-09 10:00:00.000 [compiler] INFO: Starting compilation with args: app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := NewKotlinWatcher()
	proc := model.Process{PID: 7, Type: "KOTLIN_DAEMON", CommandLine: "-Dkotlin.daemon.log.path=" + path}
	first := w.Poll([]model.Process{proc})
	if len(first) != 1 || first[0].PID != 7 {
		t.Fatalf("first=%+v", first)
	}
	if again := w.Poll([]model.Process{proc}); len(again) != 0 {
		t.Fatalf("reread=%+v", again)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("2026-12-09 10:00:02.500 [compiler] INFO: Done with result 0\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	second := w.Poll([]model.Process{proc})
	if len(second) != 1 || second[0].Line == first[0].Line {
		t.Fatalf("second=%+v", second)
	}
}
