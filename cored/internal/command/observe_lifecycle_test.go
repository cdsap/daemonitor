package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/commandline"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

type observeTransport func(*http.Request) (*http.Response, error)

func (f observeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A real child on every supported platform, without a shell reparsing argv.
func TestObserveChild(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--observe-child" {
			continue
		}
		code, _ := strconv.Atoi(os.Args[i+1])
		cwd, _ := os.Getwd()
		_ = json.NewEncoder(os.Stdout).Encode([]any{cwd, os.Args[i+2:]})
		fmt.Fprint(os.Stderr, "child stderr")
		os.Exit(code)
	}
}
func observeTestClient(t *testing.T, openFail, closeFail bool, onOpen func(), opened *sessions.BuildSessionOpenRequest, closed *sessions.BuildSessionCloseRequest) *client.Client {
	t.Helper()
	return &client.Client{HTTP: &http.Client{Transport: observeTransport(func(r *http.Request) (*http.Response, error) {
		var value any
		status := 200
		if r.URL.Path == "/v1/sessions" {
			if err := json.NewDecoder(r.Body).Decode(opened); err != nil {
				return nil, err
			}
			if onOpen != nil {
				onOpen()
			}
			value = sessions.BuildSession{BuildSessionOpenRequest: sessions.BuildSessionOpenRequest{SessionID: "test-session"}}
			if openFail {
				status = 500
			}
		} else {
			if err := json.NewDecoder(r.Body).Decode(closed); err != nil {
				return nil, err
			}
			if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 5*time.Second {
				t.Error("close lacks bounded deadline")
			}
			if r.Context().Err() != nil {
				t.Error("close used canceled context")
			}
			value = sessions.BuildSessionSummary{SessionID: "test-session", Outcome: closed.Outcome, Processes: []sessions.BuildSessionProcessSummary{}}
			if closeFail {
				status = 500
			}
		}
		data, _ := json.Marshal(value)
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
	})}}
}
func TestObserveLifecycle(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                                   string
		child, want                            int
		openFail, closeFail, startFail, cancel bool
		outputPath                             string
	}{
		{name: "fast success"}, {name: "fast failure", child: 7, want: 7},
		{name: "start failure", startFail: true, want: 127},
		{name: "open failure", openFail: true, want: 125},
		{name: "close failure", closeFail: true, want: 125},
		{name: "child and observer fail", child: 7, closeFail: true, want: 7},
		{name: "cancel during open", cancel: true, want: 130},
		{name: "output file failure", outputPath: filepath.Join(t.TempDir(), "missing", "summary.json"), want: 125},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var opened sessions.BuildSessionOpenRequest
			var closed sessions.BuildSessionCloseRequest
			var onOpen func()
			if tc.cancel {
				onOpen = cancel
			}
			c := observeTestClient(t, tc.openFail, tc.closeFail, onOpen, &opened, &closed)
			args := []string{exe, "-test.run=^TestObserveChild$", "--", "--observe-child", strconv.Itoa(tc.child), "space argument", "", "--flag=$literal"}
			if tc.startFail {
				args[0] = filepath.Join(t.TempDir(), "absent-executable")
			}
			var out, diag bytes.Buffer
			got := runObservedCommand(ctx, c, Options{CommandArgs: args, Output: "json", OutputPath: tc.outputPath}, nil, &out, &diag)
			if got != tc.want {
				t.Fatalf("exit=%d want=%d diagnostics=%s", got, tc.want, &diag)
			}
			if tc.startFail {
				if opened.AnchorPID != 0 {
					t.Fatal("opened session for failed start")
				}
				return
			}
			cwd, _ := os.Getwd()
			if opened.RootProjectPath != cwd || opened.AnchorPID <= 0 {
				t.Fatalf("open=%+v", opened)
			}
			if !tc.cancel {
				var payload []json.RawMessage
				if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
					t.Fatal(err)
				}
				var childCwd string
				var argv []string
				_ = json.Unmarshal(payload[0], &childCwd)
				_ = json.Unmarshal(payload[1], &argv)
				if childCwd != cwd || strings.Join(argv, "|") != "space argument||--flag=$literal" || !strings.Contains(diag.String(), "child stderr") {
					t.Fatalf("child output lost: %s %s", &out, &diag)
				}
			}
			if !tc.openFail {
				want := "success"
				if tc.child != 0 {
					want = "failed"
				}
				if tc.cancel {
					want = "interrupted"
				}
				if closed.Outcome != want {
					t.Fatalf("outcome=%q want %q", closed.Outcome, want)
				}
			}
			if tc.openFail || tc.closeFail || tc.outputPath != "" {
				if !strings.Contains(diag.String(), "observer_failed") || !strings.Contains(diag.String(), fmt.Sprintf("child_exit_code=%d", tc.child)) {
					t.Fatalf("missing failure diagnostic: %s", &diag)
				}
			}
		})
	}
}

type failedObserveOutput struct {
	closeErr error
	short    bool
}

func (f failedObserveOutput) Write(p []byte) (int, error) {
	if f.short {
		return len(p) - 1, nil
	}
	return 0, fmt.Errorf("output unavailable")
}
func (f failedObserveOutput) Close() error { return f.closeErr }

func TestObserveSummaryOutputFailures(t *testing.T) {
	for _, format := range []string{"plain", "json", "jsonl"} {
		t.Run(format, func(t *testing.T) {
			if err := writeObserveSummary(sessions.BuildSessionSummary{}, Options{Output: format}, failedObserveOutput{}); err == nil {
				t.Fatal("ignored output error")
			}
			if err := writeObserveSummary(sessions.BuildSessionSummary{}, Options{Output: format}, failedObserveOutput{short: true}); err == nil {
				t.Fatal("ignored short write")
			}
		})
	}
	closeErr := fmt.Errorf("close failed")
	if err := writeObserveFile(observeCloseFailure{closeErr}, []byte("summary")); !errors.Is(err, closeErr) {
		t.Fatalf("close error=%v", err)
	}
}

type observeCloseFailure struct{ err error }

func (f observeCloseFailure) Write(p []byte) (int, error) { return len(p), nil }
func (f observeCloseFailure) Close() error                { return f.err }

func TestObserveInvalidSummaryDoesNotTruncateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "summary.json")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	nan := math.NaN()
	var out bytes.Buffer
	err := writeObserveSummary(sessions.BuildSessionSummary{TotalCPUSeconds: &nan}, Options{OutputPath: path, Output: "json"}, &out)
	data, _ := os.ReadFile(path)
	if err == nil || string(data) != "previous" || out.Len() != 0 {
		t.Fatalf("invalid summary: err=%v file=%q output=%q", err, data, &out)
	}
}

func TestDetectObserveEcosystem(t *testing.T) {
	for input, want := range map[string]string{
		"/opt/gradlew": "gradle", `C:\tools\gradlew.bat`: "gradle", "GRADLE.CMD": "gradle",
		"bazelisk.exe": "bazel", "/usr/bin/xcodebuild": "xcode", "swift.exe": "xcode",
		"amper": "amper", `C:\tools\amper.bat`: "amper", "java": "generic", "kotlin": "generic", "gradle-plugin": "generic",
	} {
		if got := detectEcosystem(input); got != want {
			t.Errorf("%q=%s want %s", input, got, want)
		}
	}
}

func TestObserveTreeChild(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--observe-tree" {
			continue
		}
		if os.Args[i+1] == "sleep" {
			time.Sleep(2 * time.Minute)
			os.Exit(0)
		}
		exe, _ := os.Executable()
		child := exec.Command(exe, "-test.run=^TestObserveTreeChild$", "--", "--observe-tree", "sleep")
		// This native helper models shared process ownership, not a JVM daemon.
		shared := exec.Command(exe, "-test.run=^TestObserveTreeChild$", "--", "--observe-tree", "sleep")
		configureSharedObserveTestChild(shared)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		shared.Stdout, shared.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(81)
		}
		if err := shared.Start(); err != nil {
			_ = child.Process.Kill()
			os.Exit(82)
		}
		data, _ := json.Marshal([]int{os.Getpid(), child.Process.Pid, shared.Process.Pid})
		if os.WriteFile(os.Args[i+1], data, 0600) != nil {
			os.Exit(83)
		}
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	}
}

func TestObserveCancellationCleansOwnedDescendants(t *testing.T) {
	exe, _ := os.Executable()
	manifest := filepath.Join(t.TempDir(), "pids.json")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var pids []int
	onOpen := func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			data, err := os.ReadFile(manifest)
			if err == nil && json.Unmarshal(data, &pids) == nil && len(pids) == 3 {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Error("child did not publish descendants")
		cancel()
	}
	defer func() {
		for _, pid := range pids {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		}
	}()
	var opened sessions.BuildSessionOpenRequest
	var closed sessions.BuildSessionCloseRequest
	c := observeTestClient(t, false, false, onOpen, &opened, &closed)
	var out, diag bytes.Buffer
	start := time.Now()
	got := runObservedCommand(ctx, c, Options{CommandArgs: []string{exe, "-test.run=^TestObserveTreeChild$", "--", "--observe-tree", manifest}}, nil, &out, &diag)
	if got != 130 || closed.Outcome != "interrupted" {
		t.Fatalf("exit=%d close=%+v stderr=%s", got, closed, &diag)
	}
	if time.Since(start) > 6*time.Second {
		t.Fatal("unbounded cleanup")
	}
	if len(pids) != 3 {
		t.Fatal("missing child PIDs")
	}
	deadline := time.Now().Add(time.Second)
	for observeTestProcessRunning(pids[1]) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if observeTestProcessRunning(pids[0]) || observeTestProcessRunning(pids[1]) {
		t.Fatal("owned invocation still running")
	}
	if !observeTestProcessRunning(pids[2]) {
		t.Fatal("shared daemon was terminated")
	}
}

func TestObserveChildOutputCopyFailure(t *testing.T) {
	exe, _ := os.Executable()
	var opened sessions.BuildSessionOpenRequest
	var closed sessions.BuildSessionCloseRequest
	c := observeTestClient(t, false, false, nil, &opened, &closed)
	var diag bytes.Buffer
	got := runObservedCommand(context.Background(), c, Options{CommandArgs: []string{exe, "-test.run=^TestObserveChild$", "--", "--observe-child", "0"}}, nil, failedObserveOutput{}, &diag)
	if got != 125 || !strings.Contains(diag.String(), "observer_failed child_exit_code=0") || closed.Outcome != "success" {
		t.Fatalf("exit=%d close=%+v stderr=%s", got, closed, &diag)
	}
}

func TestObserveAlreadyCanceledCannotSucceed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	exe, _ := os.Executable()
	var out bytes.Buffer
	if got := runObservedCommand(ctx, nil, Options{CommandArgs: []string{exe}}, nil, &out, &out); got != 130 {
		t.Fatalf("exit=%d", got)
	}
}

func TestObserveConnectionFailureAndMissingCommand(t *testing.T) {
	var out, diag bytes.Buffer
	if got := runObserve(context.Background(), Options{}, nil, &out, &diag); got != 2 {
		t.Fatalf("missing command exit=%d", got)
	}
	diag.Reset()
	exe, _ := os.Executable()
	got := runObserve(context.Background(), Options{CommandArgs: []string{exe}, Socket: filepath.Join(t.TempDir(), "absent.sock"), NoAutostart: true}, nil, &out, &diag)
	if got != 125 || out.Len() != 0 || !strings.Contains(diag.String(), "observer_failed child_exit_code=unavailable") {
		t.Fatalf("connection exit=%d output=%s diagnostics=%s", got, &out, &diag)
	}
}

func TestObserveEmptySessionIDFails(t *testing.T) {
	exe, _ := os.Executable()
	c := &client.Client{HTTP: &http.Client{Transport: observeTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/sessions" {
			t.Error("closed empty session")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
	})}}
	var out, diag bytes.Buffer
	got := runObservedCommand(context.Background(), c, Options{CommandArgs: []string{exe, "-test.run=^TestObserveChild$", "--", "--observe-child", "0"}}, nil, &out, &diag)
	if got != 125 || !strings.Contains(diag.String(), "empty observation session ID") {
		t.Fatalf("exit=%d stderr=%s", got, &diag)
	}
}

func TestObserveSummaryFormatsAndFile(t *testing.T) {
	for _, format := range []string{"plain", "json", "jsonl"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "summary.json")
			summary := sessions.BuildSessionSummary{SchemaVersion: "daemonitor.observation.v1", SessionID: "example", Outcome: "success", Processes: []sessions.BuildSessionProcessSummary{}}
			var diag bytes.Buffer
			if err := writeObserveSummary(summary, Options{Output: format, OutputPath: path}, &diag); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var saved sessions.BuildSessionSummary
			if err := json.Unmarshal(data, &saved); err != nil || saved.SessionID != "example" || saved.SchemaVersion != "daemonitor.observation.v1" || saved.Outcome != "success" {
				t.Fatalf("file=%s err=%v", data, err)
			}
			if format == "plain" {
				if !strings.Contains(diag.String(), "session=example") {
					t.Fatalf("plain summary=%s", &diag)
				}
				return
			}
			var displayed sessions.BuildSessionSummary
			if err := json.Unmarshal(diag.Bytes(), &displayed); err != nil || displayed.SessionID != "example" {
				t.Fatalf("JSON summary=%s err=%v", &diag, err)
			}
			if format == "jsonl" && strings.Count(diag.String(), "\n") != 2 {
				t.Fatalf("JSONL summary=%q", &diag)
			}
		})
	}
}

func TestObserveXcodePathsPreserveArgvAndRedaction(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var opened sessions.BuildSessionOpenRequest
	var closed sessions.BuildSessionCloseRequest
	c := observeTestClient(t, false, false, nil, &opened, &closed)
	// Xcode project metadata uses macOS paths, including on Windows test runners.
	project := "/workspace/My App.xcodeproj"
	dd := filepath.Join(t.TempDir(), "Derived Data")
	args := []string{exe, "-test.run=^TestObserveChild$", "--", "--observe-child", "0", "-project", project, "-derivedDataPath", dd, "API_TOKEN=synthetic value", "-authenticationKeyID", "synthetic key value"}
	var out, diag bytes.Buffer
	if code := runObservedCommand(context.Background(), c, Options{Ecosystem: "xcode", CommandArgs: args}, nil, &out, &diag); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if opened.RootProjectPath != project || commandline.SpaceFlagValue(opened.CommandLine, "-derivedDataPath") != dd {
		t.Fatal("Xcode path metadata lost argv boundaries")
	}
	if strings.Contains(opened.CommandLine, "synthetic") || strings.Contains(opened.CommandLine, "value") {
		t.Fatal("Xcode metadata leaked a synthetic credential")
	}
	var payload []json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	var childArgs []string
	if err := json.Unmarshal(payload[1], &childArgs); err != nil {
		t.Fatal(err)
	}
	if strings.Join(childArgs, "|") != strings.Join(args[5:], "|") {
		t.Fatal("metadata quoting changed executed argv")
	}
}
