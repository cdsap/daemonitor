package model

import "testing"

func TestFallbackClassificationIsConservative(t *testing.T) {
	cases := []struct {
		procType string
		wantBS   BuildSystem
		wantRT   ProcessRuntime
		wantTC   Toolchain
	}{
		{"GRADLE_DAEMON", BuildSystemGradle, RuntimeJVM, ToolchainUnknown},
		{"GRADLE_WRAPPER", BuildSystemGradle, RuntimeUnknown, ToolchainUnknown},
		{"TEST_WORKER", BuildSystemGradle, RuntimeJVM, ToolchainUnknown},
		{"GRADLE_WORKER", BuildSystemGradle, RuntimeJVM, ToolchainUnknown},
		{"UNKNOWN_GRADLE_WORKER", BuildSystemGradle, RuntimeJVM, ToolchainUnknown},
		{"JAVA_GRADLE_RELATED", BuildSystemGradle, RuntimeJVM, ToolchainUnknown},
		{"KOTLIN_DAEMON", BuildSystemUnknown, RuntimeJVM, ToolchainKotlin},
		{"KOTLIN_TOOLCHAIN", BuildSystemAmper, RuntimeJVM, ToolchainKotlin},
		{"BAZEL_SERVER", BuildSystemBazel, RuntimeJVM, ToolchainUnknown},
		{"BAZEL_WORKER", BuildSystemBazel, RuntimeUnknown, ToolchainUnknown},
		{"BAZEL_TEST", BuildSystemBazel, RuntimeUnknown, ToolchainUnknown},
		{"BAZEL_ACTION", BuildSystemBazel, RuntimeNative, ToolchainUnknown},
		{"XCODE_BUILD", BuildSystemXcode, RuntimeNative, ToolchainUnknown},
		{"XCODE_BUILD_SERVICE", BuildSystemXcode, RuntimeNative, ToolchainUnknown},
		{"XCODE_COMPILER", BuildSystemXcode, RuntimeNative, ToolchainUnknown},
		{"XCODE_TOOL", BuildSystemXcode, RuntimeNative, ToolchainUnknown},
		{"SOMETHING_NEW", BuildSystemUnknown, RuntimeUnknown, ToolchainUnknown},
	}

	for _, tc := range cases {
		p := Process{Type: tc.procType}
		if got := p.EffectiveBuildSystem(); got != tc.wantBS {
			t.Errorf("%s EffectiveBuildSystem() = %q, want %q", tc.procType, got, tc.wantBS)
		}
		if got := p.EffectiveRuntime(); got != tc.wantRT {
			t.Errorf("%s EffectiveRuntime() = %q, want %q", tc.procType, got, tc.wantRT)
		}
		if got := p.EffectiveToolchain(); got != tc.wantTC {
			t.Errorf("%s EffectiveToolchain() = %q, want %q", tc.procType, got, tc.wantTC)
		}
	}
}

func TestExplicitClassificationOverridesFallback(t *testing.T) {
	p := Process{
		Type:        "KOTLIN_DAEMON",
		BuildSystem: BuildSystemBazel,
		Runtime:     RuntimeJVM,
		Toolchain:   ToolchainKotlin,
	}
	if p.EffectiveBuildSystem() != BuildSystemBazel {
		t.Fatalf("got %q, want BAZEL", p.EffectiveBuildSystem())
	}
	if !p.IsJVM() {
		t.Fatalf("expected IsJVM() == true")
	}

	nativeWorker := Process{
		Type:        "BAZEL_WORKER",
		BuildSystem: BuildSystemBazel,
		Runtime:     RuntimeNative,
		Toolchain:   ToolchainSwift,
	}
	if nativeWorker.IsJVM() {
		t.Fatalf("expected native Bazel worker IsJVM() == false")
	}
}

func TestAggregateResourcesAvoidsBazelDoubleCounting(t *testing.T) {
	subtreeRSS := int64(1500)
	subtreeCPU := 120.0
	serverCPU := 20.0
	workerCPU := 60.0
	testCPU := 30.0
	orphanCPU := 10.0

	procs := []Process{
		{
			PID:                100,
			StartTimeMs:        1000,
			Type:               "BAZEL_SERVER",
			BuildSystem:        BuildSystemBazel,
			RSSMemoryMB:        500,
			CPUPercent:         &serverCPU,
			SubtreeRSSMemoryMB: &subtreeRSS, // includes server 500 + worker 600 + test 200 + hidden 200
			SubtreeCPUPercent:  &subtreeCPU,
		},
		{
			PID:              101,
			StartTimeMs:      1100,
			OwnerPID:         100,
			OwnerStartTimeMs: 1000,
			Type:             "BAZEL_WORKER",
			BuildSystem:      BuildSystemBazel,
			RSSMemoryMB:      600,
			CPUPercent:       &workerCPU,
		},
		{
			PID:              102,
			StartTimeMs:      1200,
			OwnerPID:         100,
			OwnerStartTimeMs: 1000,
			Type:             "BAZEL_TEST",
			BuildSystem:      BuildSystemBazel,
			RSSMemoryMB:      200,
			CPUPercent:       &testCPU,
		},
		// Unowned process (e.g. different server not in snapshot or stale owner start time)
		{
			PID:              103,
			StartTimeMs:      1300,
			OwnerPID:         100,
			OwnerStartTimeMs: 999, // PID reused: does not match server start 1000
			Type:             "BAZEL_WORKER",
			BuildSystem:      BuildSystemBazel,
			RSSMemoryMB:      150,
			CPUPercent:       &orphanCPU,
		},
		// Duplicate entry for PID 101 should be deduplicated
		{
			PID:              101,
			StartTimeMs:      1100,
			OwnerPID:         100,
			OwnerStartTimeMs: 1000,
			Type:             "BAZEL_WORKER",
			BuildSystem:      BuildSystemBazel,
			RSSMemoryMB:      600,
			CPUPercent:       &workerCPU,
		},
	}

	got := AggregateResources(procs)
	if got.ProcessCount != 4 {
		t.Fatalf("ProcessCount = %d, want 4", got.ProcessCount)
	}
	// 1500 (server subtree) + 150 (stale-owner worker) = 1650
	if got.TotalRSSMB != 1650 {
		t.Fatalf("TotalRSSMB = %d, want 1650", got.TotalRSSMB)
	}
	if got.TotalCPU == nil || *got.TotalCPU != 130.0 {
		t.Fatalf("TotalCPU = %v, want 130.0", got.TotalCPU)
	}
}

func TestAggregateResourcesSumsXcodeFootprintOnce(t *testing.T) {
	root := int64(100)
	child := int64(250)
	zero := int64(0)
	procs := []Process{
		{PID: 30, StartTimeMs: 300, Type: "XCODE_BUILD_SERVICE", RSSMemoryMB: 120, PhysicalFootprintBytes: &root},
		{PID: 31, StartTimeMs: 310, Type: "XCODE_COMPILER", RSSMemoryMB: 280, PhysicalFootprintBytes: &child},
		{PID: 32, StartTimeMs: 320, Type: "XCODE_TOOL", RSSMemoryMB: 10, PhysicalFootprintBytes: &zero},
		{PID: 33, StartTimeMs: 330, Type: "XCODE_TOOL", RSSMemoryMB: 10},
		{PID: 30, StartTimeMs: 300, Type: "XCODE_BUILD_SERVICE", RSSMemoryMB: 120, PhysicalFootprintBytes: &root},
	}
	got := AggregateResources(procs)
	if got.ProcessCount != 4 || got.TotalRSSMB != 420 {
		t.Fatalf("count/rss = %d/%d, want 4/420", got.ProcessCount, got.TotalRSSMB)
	}
	if got.TotalFootprintBytes == nil || *got.TotalFootprintBytes != 350 {
		t.Fatalf("footprint = %v, want 350", got.TotalFootprintBytes)
	}
	if missing := AggregateResources([]Process{{PID: 1, Type: "XCODE_BUILD"}}); missing.TotalFootprintBytes != nil {
		t.Fatalf("unmeasured footprint = %v, want nil", missing.TotalFootprintBytes)
	}
}

func TestClassifyRuntimeComposition(t *testing.T) {
	jvm := Process{Type: "GRADLE_DAEMON", Runtime: RuntimeJVM}
	native := Process{Type: "XCODE_COMPILER", Runtime: RuntimeNative}
	unknown := Process{Type: "BAZEL_WORKER", Runtime: RuntimeUnknown}

	if got := ClassifyRuntimeComposition(nil); got != RuntimeCompositionEmpty {
		t.Fatalf("empty = %v", got)
	}
	if got := ClassifyRuntimeComposition([]Process{jvm}); got != RuntimeCompositionJVMOnly {
		t.Fatalf("jvm = %v", got)
	}
	if got := ClassifyRuntimeComposition([]Process{native}); got != RuntimeCompositionNativeOnly {
		t.Fatalf("native = %v", got)
	}
	if got := ClassifyRuntimeComposition([]Process{unknown}); got != RuntimeCompositionUnknownOnly {
		t.Fatalf("unknown = %v", got)
	}
	if got := ClassifyRuntimeComposition([]Process{jvm, native}); got != RuntimeCompositionMixed {
		t.Fatalf("mixed = %v", got)
	}
	if got := ClassifyRuntimeComposition([]Process{jvm, unknown}); got != RuntimeCompositionMixed {
		t.Fatalf("jvm+unknown = %v", got)
	}
}
