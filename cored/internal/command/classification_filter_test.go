package command

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/render"
)

func TestEmptyProcessesWithFilters(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"unfiltered", nil},
		{"ecosystem", []string{"--ecosystem", "bazel"}},
		{"build-system", []string{"--build-system", "bazel"}},
		{"runtime", []string{"--runtime", "native"}},
		{"toolchain", []string{"--toolchain", "swift"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := ParseArgs(append([]string{"ps"}, tc.args...))
			if err != nil {
				t.Fatal(err)
			}
			var procs []model.Process
			if len(tc.args) > 0 {
				procs = []model.Process{{PID: 1, Type: "GRADLE_DAEMON", BuildSystem: model.BuildSystemGradle, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin}}
			}
			snap := model.Snapshot{SampledAtMs: 1, Processes: filterProcesses(procs, opts)}
			for _, details := range []bool{false, true} {
				var buf bytes.Buffer
				if err := writeProcesses(&buf, snap, opts.Output, details); err != nil {
					t.Fatal(err)
				}
				if got, want := buf.String(), "sampled_at_ms=1 processes=0\nNo matching processes are currently running.\n"; got != want {
					t.Fatalf("details=%v: got %q, want %q", details, got, want)
				}
			}
		})
	}
}

func TestParseArgsAndFilterByBuildSystemRuntimeToolchain(t *testing.T) {
	opts, err := ParseArgs([]string{"ps", "--build-system", "bazel", "--runtime", "jvm", "--toolchain", "kotlin", "--json"})
	if err != nil {
		t.Fatalf("ParseArgs failed: %v", err)
	}
	if opts.BuildSystem != "BAZEL" || opts.Runtime != "JVM" || opts.Toolchain != "KOTLIN" || opts.Output != "json" {
		t.Fatalf("unexpected opts: %+v", opts)
	}

	if _, err := ParseArgs([]string{"ps", "--build-system", "invalid"}); err == nil {
		t.Fatal("expected error for invalid --build-system")
	}
	if _, err := ParseArgs([]string{"ps", "--runtime", "wasm"}); err == nil {
		t.Fatal("expected error for invalid --runtime")
	}
	if _, err := ParseArgs([]string{"ps", "--toolchain", "cobol"}); err == nil {
		t.Fatal("expected error for invalid --toolchain")
	}

	procs := []model.Process{
		{PID: 1, Type: "KOTLIN_DAEMON", BuildSystem: model.BuildSystemGradle, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin, RSSMemoryMB: 400},
		{PID: 2, Type: "BAZEL_WORKER", BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin, RSSMemoryMB: 500},
		{PID: 3, Type: "BAZEL_WORKER", BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeNative, Toolchain: model.ToolchainSwift, RSSMemoryMB: 300},
		{PID: 4, Type: "KOTLIN_TOOLCHAIN", BuildSystem: model.BuildSystemAmper, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin, RSSMemoryMB: 350},
	}

	filtered := filterProcesses(procs, opts)
	if len(filtered) != 1 || filtered[0].PID != 2 {
		t.Fatalf("filtered = %+v, want only PID 2 (Bazel Kotlin JVM worker)", filtered)
	}

	// Flat JSON preserves additive classification fields.
	var jsonBuf bytes.Buffer
	if err := render.WriteJSON(&jsonBuf, model.Snapshot{SampledAtMs: 1000, Processes: filtered}); err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Processes []map[string]any `json:"processes"`
	}
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Processes) != 1 {
		t.Fatalf("decoded count = %d, want 1", len(decoded.Processes))
	}
	p := decoded.Processes[0]
	if p["build_system"] != "BAZEL" || p["runtime"] != "JVM" || p["toolchain"] != "KOTLIN" || p["type"] != "BAZEL_WORKER" {
		t.Fatalf("unexpected JSON fields: %+v", p)
	}

	// Human-readable plain output separates by build system with runtime-aware columns.
	var plainBuf bytes.Buffer
	render.WriteProcessesPlain(&plainBuf, model.Snapshot{SampledAtMs: 1000, Processes: procs})
	out := plainBuf.String()
	for _, want := range []string{"GRADLE (1)", "BAZEL (2)", "KOTLIN TOOLCHAIN (1)", "RUNTIME", "Bazel Kotlin worker", "Bazel Swift worker"} {
		if !strings.Contains(out, want) {
			t.Errorf("plain output missing %q:\n%s", want, out)
		}
	}
}
