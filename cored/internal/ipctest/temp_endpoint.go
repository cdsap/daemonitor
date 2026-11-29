package ipctest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/ipc"
)

// TempEndpoint returns a short-lived local IPC endpoint for tests.
// On Windows it is a unique named pipe; elsewhere a Unix socket under a
// private 0700 temporary directory (never directly in the shared TempDir).
//
// When the environment denies AF_UNIX binds (common under seatbelt /
// workspace-write sandboxes), the helper skips instead of leaving API server
// tests to fail with opaque "server exited early: bind: operation not permitted".
func TempEndpoint(t testing.TB, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`\\.\pipe\daemonitor-test-%s-%d`, name, os.Getpid())
	}
	dir, err := os.MkdirTemp("", "dmn-")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".sock")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	ln, err := ipc.Default.Listen(path)
	if err != nil {
		if unixListenForbidden(err) {
			t.Skipf("unix socket listen not permitted: %v", err)
		}
		t.Fatalf("unix socket listen probe: %v", err)
	}
	_ = ln.Close()
	return path
}

func unixListenForbidden(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "permission denied")
}
