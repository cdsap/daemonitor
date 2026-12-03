package paths

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/ipc"
)

func TestDefaultSocketPathSelection(t *testing.T) {
	got := defaultSocketPath("windows", `C:\Users\x\AppData\Local\Daemonitor`)
	if !ipc.IsNamedPipe(got) {
		t.Fatalf("windows=%q want named pipe", got)
	}
	// On non-Windows hosts DefaultWindowsEndpoint returns the legacy constant;
	// on Windows it is SID-suffixed. Either form is a valid pipe path.
	_ = ipc.DefaultWindowsPipePath
	darwinSupport := filepath.FromSlash("/Users/x/Library/Application Support/Daemonitor")
	unix := defaultSocketPath("darwin", darwinSupport)
	if filepath.Base(unix) != "daemonitor-core.sock" {
		t.Fatalf("darwin=%q", unix)
	}
	if filepath.Dir(unix) != darwinSupport {
		t.Fatalf("darwin dir=%q", filepath.Dir(unix))
	}
	linuxSupport := filepath.FromSlash("/home/x/.local/share/Daemonitor")
	linux := defaultSocketPath("linux", linuxSupport)
	if filepath.Base(linux) != "daemonitor-core.sock" {
		t.Fatalf("linux=%q", linux)
	}
}

func TestDefaultWatcherDBPathEndsWithWatcherDB(t *testing.T) {
	p := DefaultWatcherDBPath()
	if filepath.Base(p) != "watcher.db" {
		t.Fatalf("path=%q", p)
	}
	if filepath.Base(filepath.Dir(p)) != "Daemonitor" {
		t.Fatalf("parent=%q", filepath.Dir(p))
	}
}

func TestDefaultSocketPathBesideAppSupport(t *testing.T) {
	sock := DefaultSocketPath()
	if runtime.GOOS == "windows" {
		if !ipc.IsNamedPipe(sock) {
			t.Fatalf("sock=%q want named pipe", sock)
		}
		if !strings.Contains(sock, `daemonitor-core`) {
			t.Fatalf("sock=%q", sock)
		}
		return
	}
	if filepath.Base(sock) != "daemonitor-core.sock" {
		t.Fatalf("sock=%q", sock)
	}
	if filepath.Dir(sock) != DefaultAppSupportDir() {
		t.Fatalf("dir=%q want %q", filepath.Dir(sock), DefaultAppSupportDir())
	}
}
