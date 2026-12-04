//go:build !windows

package command

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"github.com/mattn/go-isatty"
)

func configureObservedCommand(cmd *exec.Cmd) (func(), func()) {
	// Keep interactive children in the terminal's foreground group. Moving them
	// to a background group would stop terminal reads with SIGTTIN.
	if isatty.IsTerminal(os.Stdin.Fd()) {
		return func() {}, func() {}
	}
	// A private process group contains the invocation and its non-detached
	// descendants, never the caller or an already-running shared build daemon.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return func() {}, func() {}
}

func observedExitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}
