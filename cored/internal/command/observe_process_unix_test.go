//go:build !windows

package command

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/shirou/gopsutil/v4/process"
)

func configureSharedObserveTestChild(cmd *exec.Cmd) {
	// A separate group establishes shared ownership without attracting JVM probes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func TestObserveChildSignalExit(t *testing.T) {
	var opened sessions.BuildSessionOpenRequest
	var closed sessions.BuildSessionCloseRequest
	c := observeTestClient(t, false, false, nil, &opened, &closed)
	var out, diag bytes.Buffer
	got := runObservedCommand(context.Background(), c, Options{CommandArgs: []string{"/bin/sh", "-c", "kill -TERM $$"}}, nil, &out, &diag)
	if got != 143 || closed.Outcome != "failed" {
		t.Fatalf("signal exit=%d close=%+v", got, closed)
	}
}

func observeTestProcessRunning(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	p, err := process.NewProcess(int32(pid))
	if err != nil {
		return true
	}
	states, err := p.Status()
	if err != nil {
		return true
	}
	for _, state := range states {
		if state == "Z" || state == "zombie" {
			return false
		}
	}
	return true
}

func TestObserveSignalCancellation(t *testing.T) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	exe, _ := os.Executable()
	onOpen := func() {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		<-ctx.Done()
	}
	var opened sessions.BuildSessionOpenRequest
	var closed sessions.BuildSessionCloseRequest
	c := observeTestClient(t, false, false, onOpen, &opened, &closed)
	var out, diag bytes.Buffer
	got := runObservedCommand(ctx, c, Options{CommandArgs: []string{exe, "-test.run=^TestObserveChild$", "--", "--observe-child", "0"}}, nil, &out, &diag)
	if got != 130 || closed.Outcome != "interrupted" {
		t.Fatalf("signal cancellation exit=%d close=%+v", got, closed)
	}
}
