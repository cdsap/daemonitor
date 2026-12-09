package tui

import (
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestMultiBuildSystemSectionsAndMixedBazelLayout(t *testing.T) {
	subtree := int64(1400)
	footprint := int64(405 * 1024 * 1024)
	procs := []model.Process{
		{PID: 10, StartTimeMs: 100, Type: "GRADLE_DAEMON", BuildSystem: model.BuildSystemGradle, Runtime: model.RuntimeJVM, RSSMemoryMB: 856},
		{PID: 11, StartTimeMs: 101, Type: "KOTLIN_DAEMON", BuildSystem: model.BuildSystemGradle, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin, RSSMemoryMB: 614},
		{PID: 20, StartTimeMs: 200, Type: "BAZEL_SERVER", BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeJVM, RSSMemoryMB: 500, SubtreeRSSMemoryMB: &subtree},
		{PID: 21, StartTimeMs: 201, ParentPID: 20, OwnerPID: 20, OwnerStartTimeMs: 200, Type: "BAZEL_WORKER", BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin, RSSMemoryMB: 450},
		{PID: 22, StartTimeMs: 202, ParentPID: 20, OwnerPID: 20, OwnerStartTimeMs: 200, Type: "BAZEL_WORKER", BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeNative, Toolchain: model.ToolchainSwift, RSSMemoryMB: 310},
		{PID: 30, StartTimeMs: 300, Type: "XCODE_BUILD_SERVICE", BuildSystem: model.BuildSystemXcode, Runtime: model.RuntimeNative, RSSMemoryMB: 420, PhysicalFootprintBytes: &footprint},
		{PID: 40, StartTimeMs: 400, Type: "KOTLIN_TOOLCHAIN", BuildSystem: model.BuildSystemAmper, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin, RSSMemoryMB: 400},
	}

	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.connected, m.lastUpdated, m.width, m.height = true, fixedNow(), 120, 40
	m.applySnapshot(model.Snapshot{SampledAtMs: fixedNow().UnixMilli(), Processes: procs})

	if len(m.sections) != 4 {
		t.Fatalf("got %d sections, want 4", len(m.sections))
	}
	wantOrder := []model.BuildSystem{model.BuildSystemGradle, model.BuildSystemBazel, model.BuildSystemXcode, model.BuildSystemAmper}
	for i, want := range wantOrder {
		if m.sections[i].buildSystem != want {
			t.Errorf("section[%d] = %s, want %s", i, m.sections[i].buildSystem, want)
		}
	}
	// Bazel section total must use subtree RSS (1400 MB) without double-counting workers.
	if m.sections[1].summary.TotalRSSMB != 1400 || m.sections[1].summary.ProcessCount != 3 {
		t.Errorf("Bazel summary = %+v, want count=3 rss=1400", m.sections[1].summary)
	}

	rendered := m.View().Content
	for _, want := range []string{
		"GRADLE (2)",
		"BAZEL (3)",
		"XCODE (1)",
		"405 MB footprint",
		"KOTLIN TOOLCHAIN (1)",
		"RUNTIME",
		"Kotlin worker",
		"Swift worker",
		"Kotlin Toolchain",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered TUI missing %q:\n%s", want, rendered)
		}
	}

	// Navigation across section boundaries skips headers and selects every process row.
	if m.selectedPID != 10 {
		t.Fatalf("initial selectedPID = %d, want 10", m.selectedPID)
	}
	for _, wantPID := range []int64{11, 20, 21, 22, 30, 40} {
		next, _ := m.Update(key('j'))
		m = next.(Model)
		if m.selectedPID != wantPID {
			t.Fatalf("after j: selectedPID = %d, want %d", m.selectedPID, wantPID)
		}
	}

	// Collapsing selected section (Amper) hides its row, keeps its header total, and moves selection cleanly.
	next, _ := m.Update(key('z'))
	m = next.(Model)
	if !m.collapsedSections[model.BuildSystemAmper] {
		t.Fatalf("expected Amper section collapsed")
	}
	if len(m.displayRows) != 6 {
		t.Fatalf("got %d visible rows after collapsing Amper, want 6", len(m.displayRows))
	}

	// Kill-all safety: 'X' still targets ALL 7 processes in snapshot even when a section is collapsed.
	next, _ = m.Update(key('X'))
	m = next.(Model)
	if m.pendingKill == nil || !m.pendingKill.all || len(m.pendingKill.targets) != 7 {
		t.Fatalf("kill-all targets = %v, want all 7 processes", m.pendingKill)
	}
}
