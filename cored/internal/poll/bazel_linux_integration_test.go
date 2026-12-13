//go:build linux

package poll

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/commandline"
	"github.com/shirou/gopsutil/v4/process"
)

// Opt-in: requires Bazel, g++, network access for Bazel's own dependencies, and
// permission to create Linux sandboxes. Uses two real warm Bazel servers.
func TestBazelLinuxNativeActions(t *testing.T) {
	if os.Getenv("DAEMONITOR_BAZEL_INTEGRATION") != "1" {
		t.Skip("set DAEMONITOR_BAZEL_INTEGRATION=1 on Linux with Bazel and g++")
	}
	bazel, err := exec.LookPath("bazel")
	if err != nil {
		t.Fatal(err)
	}
	compiler, err := exec.LookPath("g++")
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	files := map[string]string{
		"MODULE.bazel": "module(name = \"rss_repro\")\n",
		"action.cc": `#include <chrono>
#include <thread>
#include <vector>
int main(int argc, char**) {
 std::vector<unsigned char> memory(32 * 1024 * 1024, 1);
 if (argc > 1) std::this_thread::sleep_for(std::chrono::seconds(15));
 return memory[0] == 1 ? 0 : 1;
}
`,
		"BUILD.bazel": `genrule(
 name = "native", srcs = ["action.cc"], outs = ["rss_action"],
 cmd = "` + compiler + ` -std=c++17 -O0 $(location action.cc) -o $@", executable = True,
)
genrule(
 name = "hold", tools = [":native"], outs = ["held.txt"],
 cmd = "$(location :native) hold && echo done > $@",
)
genrule(
 name = "fast", tools = [":native"], outs = ["fast.txt"],
 cmd = "$(location :native) && echo done > $@",
)
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	bases := []string{filepath.Join(workspace, "base-one"), filepath.Join(workspace, "base-two")}
	command := func(base string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bazel, append([]string{"--ignore_all_rc_files", "--output_user_root=" + filepath.Join(workspace, "user-root"), "--output_base=" + base}, args...)...)
		cmd.Dir = workspace
		return cmd
	}
	for _, base := range bases {
		// Shut down servers before TempDir removes their output bases.
		t.Cleanup(func() {
			shutdown, stop := context.WithTimeout(context.Background(), 20*time.Second)
			defer stop()
			cmd := exec.CommandContext(shutdown, bazel, "--ignore_all_rc_files", "--output_user_root="+filepath.Join(workspace, "user-root"), "--output_base="+base, "shutdown")
			cmd.Dir = workspace
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("shutdown: %v %s", err, output)
			}
		})
		output, err := command(base, "build", "//:native", "--spawn_strategy=linux-sandbox").CombinedOutput()
		if err != nil {
			t.Fatalf("C++ build: %v\n%s", err, output)
		}
	}
	type result struct {
		output []byte
		err    error
	}
	done := make(chan result, 2)
	for _, base := range bases {
		cmd := command(base, "build", "//:hold", "--spawn_strategy=linux-sandbox")
		go func() { output, err := cmd.CombinedOutput(); done <- result{output, err} }()
	}
	c := NewCollector()
	defer c.Close()
	c.Heap.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	consecutive := 0
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) && consecutive < 3 {
		snapshot, err := c.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		roots := map[int32]string{}
		for _, row := range snapshot.Processes {
			for _, base := range bases {
				if row.Type == "BAZEL_SERVER" && row.BazelOutputBase == base {
					roots[row.PID] = base
				}
			}
		}
		found := map[string]bool{}
		for _, row := range snapshot.Processes {
			if commandline.CommandExecutable(row.CommandLine) != "rss_action" {
				continue
			}
			base, ok := roots[row.OwnerPID]
			if !ok {
				t.Fatalf("native action has no matching output-base owner: %+v", row)
			}
			// Independently walk OS parent identities, including hidden sandbox/shell
			// wrappers, and record the exact ground truth alongside snapshot JSON.
			pid := row.PID
			reached := false
			sandbox := false
			for depth := 0; depth < maxBazelAncestryDepth; depth++ {
				p, err := process.NewProcess(pid)
				if err != nil {
					t.Fatal(err)
				}
				parent, err := p.Ppid()
				if err != nil {
					t.Fatal(err)
				}
				start, err := p.CreateTime()
				if err != nil {
					t.Fatal(err)
				}
				name, _ := p.Name()
				if name == "linux-sandbox" {
					sandbox = true
				}
				t.Logf("OS pid=%d ppid=%d start_ms=%d name=%s", pid, parent, start, name)
				if pid == row.OwnerPID {
					reached = start == row.OwnerStartTimeMs
					break
				}
				pid = parent
			}
			if !reached || !sandbox || row.Type != "BAZEL_ACTION" || row.ResidentBytes == nil || *row.ResidentBytes < 32*1024*1024 {
				t.Fatalf("missing RSS/owner: %+v", row)
			}
			encoded, _ := json.Marshal(row)
			t.Logf("snapshot %s", encoded)
			if !strings.Contains(row.CommandLine, "hold") {
				t.Fatal("unexpected short action")
			}
			found[base] = true
		}
		if len(found) == 2 {
			consecutive++
		} else {
			consecutive = 0
		}
		time.Sleep(time.Second)
	}
	for range bases {
		result := <-done
		if result.err != nil {
			t.Fatalf("sandboxed action: %v\n%s", result.err, result.output)
		}
	}
	if consecutive < 3 {
		t.Fatal("did not capture both sandboxed actions over three one-second polls")
	}
	// Complete a short native action entirely between collector polls.
	if output, err := command(bases[0], "build", "//:fast", "--spawn_strategy=linux-sandbox").CombinedOutput(); err != nil {
		t.Fatalf("short action: %v\n%s", err, output)
	}
	t.Log("short action completed between polls; no retroactive process row is expected")
	snapshot, err := c.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range snapshot.Processes {
		if commandline.CommandExecutable(row.CommandLine) == "rss_action" {
			t.Fatalf("finished action retained: %+v", row)
		}
	}
}
