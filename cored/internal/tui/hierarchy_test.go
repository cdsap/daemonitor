package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestHierarchyAggregatesDaemonAndDescendantsOnce(t *testing.T) {
	root := model.Process{PID: 100, StartTimeMs: 10, Type: "GRADLE_DAEMON", RSSMemoryMB: 100, CPUPercent: floatPtr(10)}
	worker := model.Process{PID: 101, ParentPID: 100, StartTimeMs: 11, Type: "GRADLE_WORKER", RSSMemoryMB: 40, CPUPercent: floatPtr(4)}
	testExecutor := model.Process{PID: 102, ParentPID: 101, StartTimeMs: 12, Type: "GRADLE_WORKER", RSSMemoryMB: 60, CPUPercent: floatPtr(6)}
	other := model.Process{PID: 200, StartTimeMs: 20, Type: "KOTLIN_DAEMON", RSSMemoryMB: 70, CPUPercent: floatPtr(7)}

	h := newProcessHierarchy()
	rows := h.rows([]model.Process{root, worker, testExecutor, other}, true)
	if len(rows) != 4 || !rows[0].groupRoot || rows[0].children != 2 {
		t.Fatalf("rows=%+v", rows)
	}
	if rows[0].process.RSSMemoryMB != 200 {
		t.Fatalf("aggregate RSS=%d want 200", rows[0].process.RSSMemoryMB)
	}
	if rows[0].process.CPUPercent == nil || *rows[0].process.CPUPercent != 20 {
		t.Fatalf("aggregate CPU=%v want 20", rows[0].process.CPUPercent)
	}
	if rows[1].process.PID != worker.PID || rows[2].process.PID != testExecutor.PID || rows[3].process.PID != other.PID {
		t.Fatalf("unexpected row order: %d, %d, %d, %d", rows[0].process.PID, rows[1].process.PID, rows[2].process.PID, rows[3].process.PID)
	}
}

func TestHierarchyTreatsBazelServerAsGroupRoot(t *testing.T) {
	root := model.Process{PID: 300, StartTimeMs: 10, Type: "BAZEL_SERVER", RSSMemoryMB: 200, CPUPercent: floatPtr(5)}
	child := model.Process{PID: 301, ParentPID: 300, StartTimeMs: 11, Type: "JAVA_GRADLE_RELATED", RSSMemoryMB: 50, CPUPercent: floatPtr(2)}
	h := newProcessHierarchy()
	rows := h.rows([]model.Process{root, child}, true)
	if len(rows) != 2 || !rows[0].groupRoot || rows[0].children != 1 {
		t.Fatalf("bazel root rows=%+v", rows)
	}
	if rows[0].process.RSSMemoryMB != 250 {
		t.Fatalf("aggregate RSS=%d want 250", rows[0].process.RSSMemoryMB)
	}
}

func TestHierarchyPreservesOwnershipAcrossReparenting(t *testing.T) {
	root := model.Process{PID: 100, StartTimeMs: 10, Type: "GRADLE_DAEMON"}
	worker := model.Process{PID: 101, ParentPID: 100, StartTimeMs: 11, Type: "GRADLE_WORKER"}
	h := newProcessHierarchy()
	if got := h.rows([]model.Process{root, worker}, true); len(got) != 2 {
		t.Fatalf("initial rows=%d", len(got))
	}
	worker.ParentPID = 1 // OS reparenting after an intermediate parent exits.
	rows := h.rows([]model.Process{root, worker}, true)
	if !rows[0].groupRoot || rows[0].children != 1 {
		t.Fatalf("ownership was lost after reparenting: %+v", rows)
	}
}

func TestHierarchyDoesNotReusePIDAcrossStartTime(t *testing.T) {
	root := model.Process{PID: 100, StartTimeMs: 10, Type: "GRADLE_DAEMON"}
	oldWorker := model.Process{PID: 101, ParentPID: 100, StartTimeMs: 11, Type: "GRADLE_WORKER"}
	h := newProcessHierarchy()
	h.rows([]model.Process{root, oldWorker}, true)

	newWorker := model.Process{PID: 101, ParentPID: 1, StartTimeMs: 99, Type: "GRADLE_WORKER"}
	rows := h.rows([]model.Process{root, newWorker}, true)
	if rows[0].groupRoot {
		t.Fatalf("PID reuse incorrectly retained old ownership: %+v", rows)
	}
}

func TestGroupedViewControlsAndDetailsUseSelectedProcess(t *testing.T) {
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.applySnapshot(model.Snapshot{SampledAtMs: 1, Processes: []model.Process{
		{PID: 100, StartTimeMs: 10, Type: "GRADLE_DAEMON", RSSMemoryMB: 100},
		{PID: 101, ParentPID: 100, StartTimeMs: 11, Type: "GRADLE_WORKER", RSSMemoryMB: 20},
	}})
	next, _ := m.Update(key('v'))
	m = next.(Model)
	if !m.groupedView || !m.displayRows[0].groupRoot {
		t.Fatalf("grouped view not enabled: %+v", m.displayRows)
	}
	next, _ = m.Update(key('C'))
	m = next.(Model)
	if len(m.displayRows) != 1 || m.displayRows[0].process.PID != 100 {
		t.Fatalf("collapse all rows=%+v", m.displayRows)
	}
	next, _ = m.Update(key('E'))
	m = next.(Model)
	if len(m.displayRows) != 2 {
		t.Fatalf("expand all rows=%+v", m.displayRows)
	}
}

func TestGroupedViewCollapseExpandAllIncludesBazelRoots(t *testing.T) {
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.applySnapshot(model.Snapshot{SampledAtMs: 1, Processes: []model.Process{
		{PID: 300, StartTimeMs: 10, Type: "BAZEL_SERVER", BuildSystem: model.BuildSystemBazel, RSSMemoryMB: 200},
		{PID: 301, ParentPID: 300, StartTimeMs: 11, Type: "BAZEL_WORKER", BuildSystem: model.BuildSystemBazel, RSSMemoryMB: 40},
	}})
	next, _ := m.Update(key('v'))
	m = next.(Model)
	if !m.groupedView || !m.displayRows[0].groupRoot || m.displayRows[0].process.Type != "BAZEL_SERVER" {
		t.Fatalf("bazel grouped view not enabled: %+v", m.displayRows)
	}
	next, _ = m.Update(key('C'))
	m = next.(Model)
	if len(m.displayRows) != 1 || m.displayRows[0].process.PID != 300 {
		t.Fatalf("collapse all should keep bazel root only: %+v", m.displayRows)
	}
	next, _ = m.Update(key('E'))
	m = next.(Model)
	if len(m.displayRows) != 2 {
		t.Fatalf("expand all should restore bazel child: %+v", m.displayRows)
	}
}

func floatPtr(v float64) *float64 { return &v }

func key(code rune) tea.KeyPressMsg { return tea.KeyPressMsg(tea.Key{Code: code}) }

func TestBazelOwnerBridgeAndSubtreeTotals(t *testing.T) {
	rss := int64(350)
	root := model.Process{PID: 10, StartTimeMs: 100, Type: "BAZEL_SERVER", RSSMemoryMB: 100, SubtreeRSSMemoryMB: &rss, SubtreeCPUPercent: floatPtr(15)}
	child := model.Process{PID: 12, ParentPID: 11, StartTimeMs: 120, Type: "BAZEL_WORKER", OwnerPID: 10, OwnerStartTimeMs: 100, RSSMemoryMB: 50}
	h := newProcessHierarchy()
	rows := h.rows([]model.Process{root, child}, true)
	if len(rows) != 2 || !rows[0].groupRoot || rows[0].children != 1 || rows[0].process.RSSMemoryMB != 350 || *rows[0].process.CPUPercent != 15 {
		t.Fatalf("rows=%+v", rows)
	}
	// A new server incarnation must not inherit the old server's worker.
	root.StartTimeMs = 110
	rows = h.rows([]model.Process{root, child}, true)
	if rows[0].children != 0 {
		t.Fatalf("reused owner inherited child: %+v", rows)
	}
	child.ParentPID = root.PID
	fresh := newProcessHierarchy()
	rows = fresh.rows([]model.Process{root, child}, true)
	if rows[0].children != 0 {
		t.Fatalf("direct parent reused its PID: %+v", rows)
	}
	// Hidden-only subtrees still display their full footprint without a fake group-root arrow.
	rows = h.rows([]model.Process{root}, true)
	if rows[0].groupRoot || rows[0].process.RSSMemoryMB != 350 {
		t.Fatalf("hidden-only row=%+v", rows[0])
	}
}

func TestHierarchyTreatsXcodeBuildServiceAsGroupRoot(t *testing.T) {
	fpRoot, fpChild := int64(100*1024*1024), int64(250*1024*1024)
	root := model.Process{PID: 400, StartTimeMs: 10, Type: "XCODE_BUILD_SERVICE", RSSMemoryMB: 120, PhysicalFootprintBytes: &fpRoot, CPUPercent: floatPtr(5)}
	child := model.Process{PID: 401, ParentPID: 400, StartTimeMs: 11, Type: "XCODE_COMPILER", RSSMemoryMB: 280, PhysicalFootprintBytes: &fpChild, CPUPercent: floatPtr(95)}
	h := newProcessHierarchy()
	rows := h.rows([]model.Process{root, child}, true)
	if len(rows) != 2 || !rows[0].groupRoot || rows[0].children != 1 {
		t.Fatalf("xcode root rows=%+v", rows)
	}
	if rows[0].process.RSSMemoryMB != 400 {
		t.Fatalf("aggregate RSS=%d want 400", rows[0].process.RSSMemoryMB)
	}
	if rows[0].process.PhysicalFootprintBytes == nil || *rows[0].process.PhysicalFootprintBytes != fpRoot+fpChild {
		t.Fatalf("aggregate footprint=%v want %d", rows[0].process.PhysicalFootprintBytes, fpRoot+fpChild)
	}
}

func TestXcodeBuildRootsStaySeparateFromSharedAndOrphanProcesses(t *testing.T) {
	a := model.Process{PID: 700, StartTimeMs: 10, Type: "XCODE_BUILD", RSSMemoryMB: 100}
	b := model.Process{PID: 710, StartTimeMs: 10, Type: "XCODE_BUILD", RSSMemoryMB: 100}
	child := model.Process{PID: 701, ParentPID: 700, StartTimeMs: 11, Type: "XCODE_COMPILER", RSSMemoryMB: 20}
	shared := model.Process{PID: 720, ParentPID: 1, StartTimeMs: 5, Type: "XCODE_BUILD_SERVICE"}
	orphan := model.Process{PID: 721, ParentPID: 1, StartTimeMs: 11, Type: "XCODE_COMPILER"}
	h := newProcessHierarchy()
	rows := h.rows([]model.Process{a, b, child, shared, orphan}, true)
	if len(rows) != 5 || !rows[0].groupRoot || rows[0].children != 1 || rows[0].process.RSSMemoryMB != 120 || identity(rows[0].target) != identity(a) || identity(rows[1].target) != identity(child) {
		t.Fatalf("rows=%+v", rows)
	}
	unknown := child
	unknown.StartTimeMs = 0
	fresh := newProcessHierarchy()
	for _, row := range fresh.rows([]model.Process{a, unknown}, true) {
		if row.groupRoot || row.child {
			t.Fatal("unknown incarnation was grouped")
		}
	}
	// Project/label changes never affect physical identity or imply ownership.
	a.ProjectPath = strPtrForHierarchy("/another/App.xcodeproj")
	child.ParentPID = 1
	rows = h.rows([]model.Process{a, b, child, shared, orphan}, true)
	for _, row := range rows {
		if row.groupRoot || row.child {
			t.Fatalf("reparented process retained Xcode ownership: %+v", rows)
		}
	}
}

func strPtrForHierarchy(s string) *string { return &s }
