package poll

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

// Each helper retains its child until stdin closes. Only the root has server
// markers; descendants have their own argv and real OS parent identities.
func TestBazelActionTreeHelper(t *testing.T) {
	var dir string
	level := -1
	for _, arg := range os.Args {
		if strings.HasPrefix(arg, "--action-dir=") {
			dir = strings.TrimPrefix(arg, "--action-dir=")
		}
		if strings.HasPrefix(arg, "--action-level=") {
			level, _ = strconv.Atoi(strings.TrimPrefix(arg, "--action-level="))
		}
	}
	if level < 0 {
		return
	}
	// JVM attach tools can send SIGQUIT to the simulated Bazel server.
	// The Go runtime would dump its stacks and exit between polls.
	if level == 0 {
		signal.Ignore(syscall.SIGQUIT)
	}
	pids := []int{os.Getpid()}
	if level < 3 {
		name := []string{"server", "linux-sandbox", "sh", "g++"}[level+1]
		cmd := exec.Command(filepath.Join(dir, name), "-test.run=^TestBazelActionTreeHelper$", "--", "--action-dir="+dir, fmt.Sprintf("--action-level=%d", level+1))
		cmd.Stderr = os.Stderr
		input, err := cmd.StdinPipe()
		if err != nil {
			panic(err)
		}
		output, err := cmd.StdoutPipe()
		if err != nil {
			panic(err)
		}
		if err := cmd.Start(); err != nil {
			panic(err)
		}
		var children []int
		if err := json.NewDecoder(output).Decode(&children); err != nil {
			panic(err)
		}
		pids = append(pids, children...)
		defer func() { _ = input.Close(); _ = cmd.Wait() }()
	}
	_ = json.NewEncoder(os.Stdout).Encode(pids)
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func startBazelActionTree(t *testing.T) ([]int, func()) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range []string{"server", "linux-sandbox", "sh", "g++"} {
		if err := os.WriteFile(filepath.Join(dir, name), binary, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "server"), "-test.run=^TestBazelActionTreeHelper$", "--", "--action-dir="+dir, "--action-level=0", "-jar", "/install/A-server.jar", "--product_name=Bazel", "--output_base="+dir)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	var once sync.Once
	stop := func() { once.Do(func() { _ = input.Close(); _ = cmd.Wait(); cancel() }) }
	t.Cleanup(stop)
	var pids []int
	if err := json.NewDecoder(output).Decode(&pids); err != nil {
		t.Fatal(err)
	}
	return pids, stop
}

type unavailableActionRSS struct{ platform.PlatformCollector }

func (p unavailableActionRSS) CollectProcess(ctx context.Context, id telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics {
	metrics := p.PlatformCollector.CollectProcess(ctx, id)
	metrics.ResidentBytes = telemetry.IntUnavailable(telemetry.NotCollected, "test")
	return metrics
}

func TestSnapshotBazelNativeActionsThroughWrappers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix sandbox process names")
	}
	first, stopFirst := startBazelActionTree(t)
	second, _ := startBazelActionTree(t)
	trees := [][]int{first, second}
	c := NewCollector()
	defer c.Close()
	c.Heap.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	for poll := 0; poll < 3; poll++ {
		if poll > 0 {
			time.Sleep(time.Second)
		}
		if poll == 2 {
			c.Platform = unavailableActionRSS{c.Platform}
		}
		snapshot, err := c.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		var decoded model.Snapshot
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		rows := map[int32]model.Process{}
		for _, row := range decoded.Processes {
			rows[row.PID] = row
		}
		if rows[int32(first[0])].BazelOutputBase == rows[int32(second[0])].BazelOutputBase {
			t.Fatal("output bases not isolated")
		}
		for _, tree := range trees {
			root, rootOK := rows[int32(tree[0])]
			leaf, leafOK := rows[int32(tree[3])]
			if !rootOK || !leafOK {
				t.Fatalf("poll %d missing server/native action; tree=%v", poll, tree)
			}
			if leaf.Type != "BAZEL_ACTION" || leaf.BuildSystem != model.BuildSystemBazel || leaf.Runtime != model.RuntimeNative || leaf.Toolchain != model.ToolchainCPP || leaf.ParentPID != int32(tree[2]) || leaf.OwnerPID != root.PID || leaf.OwnerStartTimeMs != root.StartTimeMs || root.StartTimeMs <= 0 {
				t.Fatalf("incorrect action identity: %+v root=%+v", leaf, root)
			}
			if poll < 2 && (leaf.ResidentBytes == nil || *leaf.ResidentBytes <= 0 || leaf.RSSMemoryMB != *leaf.ResidentBytes/(1024*1024)) {
				t.Fatalf("missing RSS: %+v", leaf)
			}
			if poll == 2 && (leaf.ResidentBytes != nil || leaf.RSSMemoryMB != 0) {
				t.Fatalf("invented unavailable RSS: %+v", leaf)
			}
			if leaf.HeapAvailable || len(leaf.HeapProbeDiagnostics) != 0 {
				t.Fatal("native action received JVM probes")
			}
			if root.ActiveWorkerCount != 0 || root.ActiveSandboxedActionCount != 1 {
				t.Fatalf("action counted twice or as worker: %+v", root)
			}
			t.Logf("poll=%d OS tree server=%d -> linux-sandbox=%d -> sh=%d -> g++=%d owner=(%d,%d)", poll, tree[0], tree[1], tree[2], tree[3], leaf.OwnerPID, leaf.OwnerStartTimeMs)
		}
	}
	stopFirst()
	snapshot, err := c.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	secondPresent := false
	for _, row := range snapshot.Processes {
		for _, pid := range first {
			if row.PID == int32(pid) {
				t.Fatalf("exited process retained: %+v", row)
			}
		}
		if row.PID == int32(second[3]) {
			secondPresent = true
		}
	}
	if !secondPresent {
		t.Fatal("stopping one server removed the other server's action")
	}
}
