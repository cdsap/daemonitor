package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/bootstrap"
	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/commandline"
	"github.com/cdsap/daemonitor/cored/internal/distribution"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
	"github.com/cdsap/daemonitor/cored/internal/render"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/shirou/gopsutil/v4/process"
)

// observeFailureExitCode is used only when the child succeeded (or never ran).
const observeFailureExitCode = 125

func runObserve(ctx context.Context, opts Options, rest []string, stdout, stderr io.Writer) int {
	if distribution.Restricted() {
		fmt.Fprintln(stderr, distribution.ErrUnavailable)
		return 2
	}
	cmdArgs := opts.CommandArgs
	if len(cmdArgs) == 0 {
		cmdArgs = rest
	}
	if len(cmdArgs) == 0 {
		fmt.Fprintln(stderr, "daemonitor-cli: observe requires a command after -- (for example: daemonitor-cli observe -- xcodebuild ...)")
		return 2
	}

	res, err := bootstrap.Connect(ctx, bootstrap.Options{
		Socket:    opts.Socket,
		Autostart: !opts.NoAutostart,
		Stderr:    stderr,
	})
	if err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: observer_failed child_exit_code=unavailable: %v\n", err)
		if ctx.Err() != nil {
			return 130
		}
		return observeFailureExitCode
	}
	return runObservedCommand(ctx, res.Client, opts, rest, stdout, stderr)
}

func runObservedCommand(ctx context.Context, c *client.Client, opts Options, rest []string, stdout, stderr io.Writer) int {
	if distribution.Restricted() {
		fmt.Fprintln(stderr, distribution.ErrUnavailable)
		return 2
	}
	cmdArgs := opts.CommandArgs
	if len(cmdArgs) == 0 {
		cmdArgs = rest
	}

	cwd, _ := os.Getwd()
	rawCmdLine := strings.Join(cmdArgs, " ")
	ecosystem := opts.Ecosystem
	if ecosystem == "" {
		ecosystem = detectEcosystem(cmdArgs[0])
	}
	redactedCmdLine := redaction.RedactCommandLine(rawCmdLine)
	if ecosystem == "xcode" {
		rawCmdLine = commandline.FormatArgs(cmdArgs)
		redactedCmdLine = commandline.FormatArgs(redaction.RedactArgs(cmdArgs))
	}
	projectPath := opts.Project
	if projectPath == "" {
		var cwdPtr *string
		if cwd != "" {
			cwdPtr = &cwd
		}
		if ecosystem == "xcode" {
			if extracted := classification.ExtractXcodeProjectPath(rawCmdLine, cwdPtr); extracted != nil {
				projectPath = *extracted
			}
		} else {
			projectPath = cwd
		}
	}

	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = 2 * time.Second
	bindProcess, releaseProcess := configureObservedCommand(cmd)
	defer releaseProcess()

	startedAtMs := time.Now().UnixMilli()
	startErr := cmd.Start()
	bindProcess()
	if err := startErr; err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: start %q: %v\n", cmdArgs[0], err)
		if ctx.Err() != nil {
			return 130
		}
		return 127
	}

	childPID := int32(cmd.Process.Pid)
	var childStartMs int64
	if proc, err := process.NewProcessWithContext(ctx, childPID); err == nil {
		if ct, err := proc.CreateTimeWithContext(ctx); err == nil {
			childStartMs = ct
		}
	}

	opened, openErr := c.OpenSession(ctx, sessions.BuildSessionOpenRequest{
		Ecosystem:         ecosystem,
		Mode:              "explicit",
		RootProjectPath:   projectPath,
		CommandLine:       redactedCmdLine,
		AnchorPID:         childPID,
		AnchorStartTimeMs: childStartMs,
		StartedAtMs:       startedAtMs,
	})
	if openErr == nil && opened.SessionID == "" {
		openErr = errors.New("empty observation session ID")
	}
	var observerErr error
	if openErr != nil {
		observerErr = fmt.Errorf("open session: %w", openErr)
	}
	waitErr := cmd.Wait()
	endedAtMs := time.Now().UnixMilli()

	exitCode := 0
	outcome := "success"
	if cmd.ProcessState != nil {
		exitCode = observedExitCode(cmd.ProcessState)
	}
	if ctx.Err() != nil {
		outcome, exitCode = "interrupted", 130
	} else if exitCode != 0 {
		outcome = "failed"
	} else if waitErr != nil {
		// Copying the child's output and waiting for inherited pipes can fail
		// independently of the child's exit status.
		observerErr = errors.Join(observerErr, fmt.Errorf("wait/output: %w", waitErr))
	}

	if openErr == nil && opened.SessionID != "" {
		closeCtx, cancel := context.WithTimeout(context.Background(), client.SessionCloseTimeout)
		defer cancel()
		summary, closeErr := c.CloseSession(closeCtx, opened.SessionID, sessions.BuildSessionCloseRequest{
			EndedAtMs: endedAtMs,
			Outcome:   outcome,
		})
		if closeErr != nil {
			observerErr = errors.Join(observerErr, fmt.Errorf("close session: %w", closeErr))
		} else {
			observerErr = errors.Join(observerErr, writeObserveSummary(summary, opts, stderr))
		}
	}

	if observerErr != nil {
		fmt.Fprintf(stderr, "\ndaemonitor-cli: observer_failed child_exit_code=%d: %v\n", exitCode, observerErr)
		if exitCode == 0 {
			return observeFailureExitCode
		}
	}
	return exitCode
}

func writeObserveSummary(summary sessions.BuildSessionSummary, opts Options, stderr io.Writer) error {
	// Serialize before touching the destination: invalid metrics cannot create a
	// successful-looking file or a partly serialized summary.
	var data bytes.Buffer
	if err := render.WriteJSON(&data, summary); err != nil {
		return fmt.Errorf("serialize summary: %w", err)
	}
	var outputErr error
	if opts.OutputPath != "" {
		f, err := os.OpenFile(opts.OutputPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err == nil {
			err = writeObserveFile(f, data.Bytes())
		}
		if err != nil {
			outputErr = fmt.Errorf("summary file %s: %w", opts.OutputPath, err)
		}
	}
	var display bytes.Buffer
	display.WriteByte('\n')
	switch opts.Output {
	case "json":
		display.Write(data.Bytes())
	case "jsonl":
		if err := render.WriteJSONLine(&display, summary); err != nil {
			return errors.Join(outputErr, err)
		}
	default:
		render.WriteSessionSummaryPlain(&display, summary)
	}
	_, err := io.Copy(stderr, &display)
	return errors.Join(outputErr, err)
}

func writeObserveFile(f io.WriteCloser, data []byte) error {
	_, writeErr := io.Copy(f, bytes.NewReader(data))
	return errors.Join(writeErr, f.Close())
}

func runSessions(ctx context.Context, c *client.Client, opts Options, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		summary, err := c.GetSession(ctx, args[0])
		if err != nil {
			fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
			return 1
		}
		if err := writeValue(stdout, summary, opts.Output, func() { render.WriteSessionSummaryPlain(stdout, summary) }); err != nil {
			fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
			return 1
		}
		return 0
	}

	limit := opts.Limit
	if limit == 0 {
		limit = 50
	}
	list, err := c.ListSessions(ctx, opts.Ecosystem, limit)
	if err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
		return 1
	}
	if err := writeValue(stdout, map[string]any{"count": len(list), "sessions": list}, opts.Output, func() {
		render.WriteSessionsPlain(stdout, list)
	}); err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
		return 1
	}
	return 0
}

func detectEcosystem(binary string) string {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(binary, `\`, "/")))
	for _, suffix := range []string{".exe", ".cmd", ".bat"} {
		if strings.HasSuffix(base, suffix) {
			base = strings.TrimSuffix(base, suffix)
			break
		}
	}
	switch base {
	case "xcodebuild", "swift", "swiftc":
		return "xcode"
	case "gradlew", "gradle":
		return "gradle"
	case "amper":
		return "amper"
	case "bazel", "bazelisk":
		return "bazel"
	default:
		return "generic"
	}
}
