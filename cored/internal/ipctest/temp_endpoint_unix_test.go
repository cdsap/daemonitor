//go:build !windows

package ipctest

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/ipc"
)

func TestTempEndpointUsesPrivateDirAndAllowsRelisten(t *testing.T) {
	endpoint := TempEndpoint(t, "relisten")
	info, err := os.Lstat(filepath.Dir(endpoint))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("parent permissions=%o want 0700", got)
	}
	if filepath.Dir(endpoint) == os.TempDir() {
		t.Fatal("endpoint parent must not be the shared TempDir")
	}

	ln, err := ipc.Default.Listen(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
}

func TestUnixListenForbiddenDetectsPermissionErrors(t *testing.T) {
	cases := []error{
		syscall.EPERM,
		syscall.EACCES,
		errors.New("listen unix /tmp/x.sock: bind: operation not permitted"),
		errors.New("restrict socket dir permissions: permission denied"),
	}
	for _, err := range cases {
		if !unixListenForbidden(err) {
			t.Fatalf("expected forbidden for %v", err)
		}
	}
	if unixListenForbidden(errors.New("listen unix /tmp/x.sock: bind: address already in use")) {
		t.Fatal("address-in-use should not be treated as forbidden")
	}
	if unixListenForbidden(nil) {
		t.Fatal("nil should not be forbidden")
	}
}
