package command

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/windows"
)

func configureObservedCommand(cmd *exec.Cmd) (func(), func()) {
	var mu sync.Mutex
	mu.Lock()
	var rootHandle windows.Handle
	var rootStart int64
	cmd.Cancel = func() error {
		// Hold handles to verified incarnations, never taskkill /T on mutable PIDs.
		// A single bounded snapshot deliberately leaves detached/shared services alone.
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		mu.Lock()
		handle, start := rootHandle, rootStart
		mu.Unlock()
		var children []windows.Handle
		if handle != 0 {
			children = observedWindowsChildren(ctx, uint32(cmd.Process.Pid), start)
		}
		var cleanupErr error
		for i := len(children) - 1; i >= 0; i-- {
			cleanupErr = errors.Join(cleanupErr, windows.TerminateProcess(children[i], 1))
			_ = windows.CloseHandle(children[i])
		}
		return errors.Join(cleanupErr, cmd.Process.Kill())
	}
	// The extra root handle stays open through Wait, preventing root PID reuse
	// while cancellation inspects ancestry. Cancel waits until binding completes.
	bind := func() {
		defer mu.Unlock()
		if cmd.Process == nil {
			return
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
		if err != nil {
			return
		}
		var created, exited, kernel, user windows.Filetime
		if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
			_ = windows.CloseHandle(h)
			return
		}
		rootHandle, rootStart = h, created.Nanoseconds()
	}
	release := func() {
		if rootHandle != 0 {
			_ = windows.CloseHandle(rootHandle)
		}
	}
	return bind, release
}

func observedWindowsChildren(ctx context.Context, root uint32, rootStart int64) []windows.Handle {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var entries []windows.ProcessEntry32
	for err = windows.Process32First(snapshot, &entry); err == nil && len(entries) < 4096; err = windows.Process32Next(snapshot, &entry) {
		entries = append(entries, entry)
	}
	var created, exited, kernel, user windows.Filetime
	times := map[uint32]int64{root: rootStart}
	var handles []windows.Handle
	for depth := 0; depth < 8 && ctx.Err() == nil; depth++ {
		added := false
		for _, entry := range entries {
			if len(handles) >= 256 || ctx.Err() != nil {
				return handles
			}
			parentStart, ok := times[entry.ParentProcessID]
			if !ok {
				continue
			}
			if _, seen := times[entry.ProcessID]; seen {
				continue
			}
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, entry.ProcessID)
			if err != nil {
				continue
			}
			keep := false
			if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) == nil && created.Nanoseconds() >= parentStart {
				// Command-line evidence excludes reusable build servers. If inspection
				// fails, leave this branch alone rather than guessing ownership.
				p, err := process.NewProcessWithContext(ctx, int32(entry.ProcessID))
				if err == nil {
					parent, parentErr := p.PpidWithContext(ctx)
					line, err := p.CmdlineWithContext(ctx)
					if err == nil && parentErr == nil && uint32(parent) == entry.ParentProcessID && !sharedObservedCommand(classification.Classify(line)) {
						times[entry.ProcessID] = created.Nanoseconds()
						handles = append(handles, h)
						keep, added = true, true
					}
				}
			}
			if !keep {
				_ = windows.CloseHandle(h)
			}
		}
		if !added {
			break
		}
	}
	return handles
}

func observedExitCode(state *os.ProcessState) int { return state.ExitCode() }

func sharedObservedCommand(kind string) bool {
	switch kind {
	case "GRADLE_DAEMON", "KOTLIN_DAEMON", "BAZEL_SERVER", "XCODE_BUILD_SERVICE":
		return true
	default:
		return false
	}
}
