package command

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func configureSharedObserveTestChild(cmd *exec.Cmd) {
	// Windows cleanup excludes reusable services by command-line classification.
	cmd.Args = append(cmd.Args, "GradleDaemon")
}

func observeTestProcessRunning(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code == 259
}

func TestWindowsDescendantCleanupRejectsReusedParentIdentity(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "-test.run=^TestObserveTreeChild$", "--", "--observe-tree", "sleep")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// A reused parent starts after the child. Its PID alone cannot own that child.
	handles := observedWindowsChildren(ctx, uint32(os.Getpid()), time.Now().Add(time.Hour).UnixNano())
	for _, h := range handles {
		_ = windows.CloseHandle(h)
	}
	if len(handles) != 0 {
		t.Fatal("accepted ancestry predating the parent incarnation")
	}
	if !observeTestProcessRunning(child.Process.Pid) {
		t.Fatal("identity check terminated the child")
	}
}
