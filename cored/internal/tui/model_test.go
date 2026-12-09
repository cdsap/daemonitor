package tui

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/clipperhouse/displaywidth"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/render"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestSortByRSSDescending(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 1_000_000,
		Processes: []model.Process{
			{PID: 1, RSSMemoryMB: 100, Type: "A"},
			{PID: 2, RSSMemoryMB: 300, Type: "B"},
			{PID: 3, RSSMemoryMB: 200, Type: "C"},
		},
	})
	if m.processes[0].PID != 2 || m.processes[1].PID != 3 || m.processes[2].PID != 1 {
		t.Fatalf("unexpected order: %+v", pids(m.processes))
	}
}

func TestSortByHeapMetrics(t *testing.T) {
	usedLow, usedHigh := int64(512), int64(2048)
	committedLow, committedHigh := int64(1024), int64(4096)
	xmxLow, xmxHigh := int64(2048), int64(8192)
	processes := []model.Process{
		{PID: 1, HeapUsedMB: &usedLow, HeapCommittedMB: &committedLow, MaxHeapMB: &xmxLow},
		{PID: 2, HeapUsedMB: &usedHigh, HeapCommittedMB: &committedHigh, MaxHeapMB: &xmxHigh},
		{PID: 3},
	}

	for _, field := range []SortField{SortHeapUsed, SortHeapCommitted, SortHeapMax} {
		m := NewModel(Config{Now: fixedNow})
		m.sortField = field
		m.applySnapshot(model.Snapshot{SampledAtMs: 1_000_000, Processes: processes})
		if got := pids(m.processes); !equalInt32s(got, []int32{2, 1, 3}) {
			t.Fatalf("field %s descending order=%v", field, got)
		}

		m.sortOrder = SortAsc
		m.sortProcesses()
		if got := pids(m.processes); !equalInt32s(got, []int32{3, 1, 2}) {
			t.Fatalf("field %s ascending order=%v", field, got)
		}
	}
}

func TestSortByFootprintKeepsZeroDistinctFromMissing(t *testing.T) {
	zero := int64(0)
	low := int64(100)
	high := int64(250)
	processes := []model.Process{
		{PID: 30, Type: "XCODE_BUILD_SERVICE", PhysicalFootprintBytes: &low},
		{PID: 31, Type: "XCODE_COMPILER", PhysicalFootprintBytes: &high},
		{PID: 32, Type: "XCODE_TOOL", PhysicalFootprintBytes: &zero},
		{PID: 33, Type: "XCODE_TOOL"},
	}
	m := NewModel(Config{Now: fixedNow})
	m.sortField = SortFootprint
	m.applySnapshot(model.Snapshot{SampledAtMs: 1_000_000, Processes: processes})
	if got := pids(m.processes); !equalInt32s(got, []int32{31, 30, 32, 33}) {
		t.Fatalf("descending footprint order=%v", got)
	}
	m.sortOrder = SortAsc
	m.sortProcesses()
	if got := pids(m.processes); !equalInt32s(got, []int32{33, 32, 30, 31}) {
		t.Fatalf("ascending footprint order=%v", got)
	}
}

func TestSortCyclesThroughHeapMetrics(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	for _, want := range []SortField{SortFootprint, SortCPU, SortPID, SortType, SortUptime, SortProject, SortHeapUsed, SortHeapCommitted, SortHeapMax, SortRSS} {
		m.cycleSortField()
		if m.sortField != want {
			t.Fatalf("sort field=%s want %s", m.sortField, want)
		}
	}
}

func equalInt32s(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSelectionPreservedByPIDAcrossReorder(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 1,
		Processes: []model.Process{
			{PID: 10, RSSMemoryMB: 50},
			{PID: 20, RSSMemoryMB: 40},
		},
	})
	m.selectedPID = 20
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 2,
		Processes: []model.Process{
			{PID: 20, RSSMemoryMB: 90},
			{PID: 10, RSSMemoryMB: 10},
			{PID: 30, RSSMemoryMB: 5},
		},
	})
	if m.selectedPID != 20 {
		t.Fatalf("selected PID=%d want 20", m.selectedPID)
	}
}

func TestSelectionMovesWhenPIDExits(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 1,
		Processes: []model.Process{
			{PID: 10, RSSMemoryMB: 50},
			{PID: 20, RSSMemoryMB: 40},
		},
	})
	m.selectedPID = 20
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 2,
		Processes: []model.Process{
			{PID: 10, RSSMemoryMB: 50},
		},
	})
	if m.selectedPID != 10 {
		t.Fatalf("selected PID=%d want 10", m.selectedPID)
	}
}

func TestPauseAndRefreshKeys(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.connected = true
	next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeySpace}))
	m = next.(Model)
	if !m.paused {
		t.Fatal("expected paused after space")
	}
	next, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: 'r'}))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected refresh command while paused")
	}
}

func TestNavigationKeys(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 1,
		Processes: []model.Process{
			{PID: 1, RSSMemoryMB: 30},
			{PID: 2, RSSMemoryMB: 20},
			{PID: 3, RSSMemoryMB: 10},
		},
	})
	m.selectedPID = 1
	next, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	m = next.(Model)
	if m.selectedPID != 2 {
		t.Fatalf("down: got %d", m.selectedPID)
	}
	next, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: 'G'}))
	m = next.(Model)
	if m.selectedPID != 3 {
		t.Fatalf("end: got %d", m.selectedPID)
	}
	next, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: 'g'}))
	m = next.(Model)
	if m.selectedPID != 1 {
		t.Fatalf("home: got %d", m.selectedPID)
	}
}

func TestErrorKeepsLastSnapshot(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 1,
		Processes:   []model.Process{{PID: 7, RSSMemoryMB: 11}},
	})
	next, _ := m.Update(snapshotFailedMsg{err: errString("boom")})
	m = next.(Model)
	if len(m.processes) != 1 || m.processes[0].PID != 7 {
		t.Fatalf("lost snapshot: %+v", m.processes)
	}
	if m.lastError == "" {
		t.Fatal("expected lastError")
	}
}

func TestSnapshotLoadedMessageUpdatesConnectionState(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.loading = true
	m.inFlight = true
	m.lastError = "previous failure"

	next, _ := m.Update(snapshotLoadedMsg{snap: model.Snapshot{
		SampledAtMs: 2,
		Processes:   []model.Process{{PID: 7, RSSMemoryMB: 11}},
	}})
	m = next.(Model)

	if !m.connected || m.loading || m.inFlight || m.lastError != "" {
		t.Fatalf("snapshot state not settled: connected=%v loading=%v inFlight=%v error=%q", m.connected, m.loading, m.inFlight, m.lastError)
	}
	if got := m.processes[0].PID; got != 7 {
		t.Fatalf("snapshot PID=%d want 7", got)
	}
}

func TestAdaptiveColumns(t *testing.T) {
	if n := len(selectColumns(120, len(rowPrefix), columnLayouts).ids); n < 11 {
		t.Fatalf("wide columns=%d", n)
	}
	if n := len(selectColumns(90, len(rowPrefix), columnLayouts).ids); n != 8 {
		t.Fatalf("medium columns=%d", n)
	}
	if n := len(selectColumns(70, len(rowPrefix), columnLayouts).ids); n != 6 {
		t.Fatalf("narrow columns=%d", n)
	}
}

func TestTruncateUnicode(t *testing.T) {
	got := truncateWidth("こんにちは世界", 5)
	if displayLen(got) > 5 {
		t.Fatalf("width=%d text=%q", displayLen(got), got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis: %q", got)
	}
}

func TestGoldenRenderSizes(t *testing.T) {
	fixed := time.Date(2026, 9, 24, 10, 42, 18, 0, time.UTC)
	m := NewModel(Config{Now: func() time.Time { return fixed }, NoColor: true})
	cpu := 84.2
	xmx := int64(4096)
	m.applySnapshot(model.Snapshot{
		SampledAtMs: fixed.UnixMilli(),
		Processes: []model.Process{
			{PID: 43122, Type: "GRADLE_DAEMON", Name: "GradleDaemon", RSSMemoryMB: 2100, CPUPercent: &cpu, MaxHeapMB: &xmx, StartTimeMs: fixed.Add(-12 * time.Minute).UnixMilli(), ProjectPath: strPtr("/tmp/daemonitor")},
			{PID: 43091, Type: "KOTLIN_DAEMON", Name: "Kotlin", RSSMemoryMB: 1300, StartTimeMs: fixed.Add(-14 * time.Minute).UnixMilli(), ProjectPath: strPtr("/tmp/daemonitor")},
		},
	})
	m.connected = true
	m.lastUpdated = fixed
	m.selectedPID = 43122

	cases := []struct {
		w, h int
	}{
		{60, 15},
		{80, 24},
		{120, 30},
	}
	for _, tc := range cases {
		m.width, m.height = tc.w, tc.h
		view := m.View()
		body := view.Content
		for _, line := range strings.Split(body, "\n") {
			if displayLen(line) > tc.w {
				t.Fatalf("%dx%d line exceeds width (%d): %q", tc.w, tc.h, displayLen(line), line)
			}
		}
		if !strings.Contains(body, "DAEMONITOR") {
			t.Fatalf("%dx%d missing header", tc.w, tc.h)
		}
	}
}

func TestGoldenEmptyAndDetails(t *testing.T) {
	fixed := time.Date(2026, 9, 24, 10, 42, 18, 0, time.UTC)
	m := NewModel(Config{Now: func() time.Time { return fixed }, NoColor: true})
	m.width, m.height = 80, 50
	m.connected = true
	m.lastUpdated = fixed
	m.applySnapshot(model.Snapshot{SampledAtMs: fixed.UnixMilli(), Processes: nil})
	body := m.View().Content
	if !strings.Contains(body, "No matching processes are currently running.\nWaiting for matching process activity…") {
		t.Fatalf("empty state missing: %s", body)
	}

	used := int64(1536)
	committed := int64(2048)
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "x", RSSMemoryMB: 1, HeapUsedMB: &used, HeapCommittedMB: &committed}
	m.detailsOpen = true
	m.detailProcess = &p
	m.detailLoading = false
	body = m.View().Content
	if !strings.Contains(body, "PROCESS DETAILS") || !strings.Contains(body, "Heap used") || !strings.Contains(body, "1.5 GB") || !strings.Contains(body, "2 GB") {
		t.Fatalf("details view unexpected: %s", body)
	}
}

func TestDetailsBuildHistoryLoadingEmptyAndFailureStates(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", StartTimeMs: 200}
	m := NewModel(Config{Now: fixedNow, NoColor: true, Client: client.New("/tmp/missing-daemonitor.sock")})
	m.width, m.height = 80, 24
	m.detailsOpen = true
	m.selectedPID = int64(p.PID)
	m.detailProcess = &p
	m.detailLoading = true
	m.detailScroll = 1000
	if body := m.View().Content; !strings.Contains(body, "Recent builds:") || !strings.Contains(body, "Loading…") {
		t.Fatalf("loading state missing: %s", body)
	}

	m.detailLoading = false
	if body := m.View().Content; !strings.Contains(body, "No build history for this daemon.") {
		t.Fatalf("empty state missing: %s", body)
	}

	next, _ := m.Update(detailsLoadedMsg{pid: 9, startMs: 200, buildsErr: errString("HTTP 500")})
	m = next.(Model)
	if body := m.View().Content; !strings.Contains(body, "Unavailable: build history unavailable: HTTP 500") {
		t.Fatalf("failure state missing: %s", body)
	}
}

func TestDetailsShowScopedBuildFieldsAndFitNarrowWidth(t *testing.T) {
	duration := 1.25
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", StartTimeMs: 200}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height = 40, 20
	m.detailsOpen = true
	m.selectedPID = int64(p.PID)
	m.detailProcess = &p
	m.detailBuilds = client.BuildsPayload{Builds: []client.BuildRecord{{
		FinalStatus: "SUCCESS", ProjectPath: "/very/long/project/path", DurationSeconds: &duration,
		StartTimeMs: 300, InferredSource: "TERMINAL", Agent: "Claude Code",
	}}}
	m.width = 120
	m.height = 40
	m.detailScroll = 1000
	body := m.View().Content
	start := "start=" + formatStart(300)
	for _, want := range []string{"SUCCESS", "project=/very/long/project/path", "duration=1.3s", start, "source=TERMINAL", "agent=Claude Code"} {
		if !strings.Contains(body, want) {
			t.Fatalf("build summary missing %q: %s", want, body)
		}
	}
	m.width = 40
	m.detailScroll = 1000
	body = m.View().Content
	if !strings.Contains(body, "SUCCESS") || !strings.Contains(body, "Recent builds:") {
		t.Fatalf("build summary missing: %s", body)
	}
	for _, line := range strings.Split(body, "\n") {
		if displayLen(line) > m.width {
			t.Fatalf("line exceeds width (%d): %q", m.width, line)
		}
	}
}

func TestDetailsRendersCautiousMemoryGrowthAnalysis(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 80, 30, true, &p
	for i, rss := range []int64{100, 180, 260, 340, 420, 500} {
		m.detailHistory = append(m.detailHistory, model.Process{PID: 9, StartTimeMs: 100, SampledAtMs: int64(i+1) * 30_000, RSSMemoryMB: rss})
	}
	m.detailScroll = 1000
	body := m.View().Content
	for _, want := range []string{"MEMORY TREND", "RSS", "180 MB → 500 MB", "+320 MB", "⚠ Sustained memory growth detected", "Heap  n/a"} {
		if !strings.Contains(body, want) {
			t.Fatalf("memory analysis missing %q: %s", want, body)
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if displayLen(line) > m.width {
			t.Fatalf("line exceeds width (%d): %q", m.width, line)
		}
	}
}

func TestDetailsMemoryAnalysisDoesNotMixProcessIncarnations(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", StartTimeMs: 200}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 80, 30, true, &p
	for i, rss := range []int64{100, 200, 300, 400, 500, 600} {
		m.detailHistory = append(m.detailHistory, model.Process{PID: 9, StartTimeMs: 100, SampledAtMs: int64(i+1) * 30_000, RSSMemoryMB: rss})
	}
	m.detailScroll = 1000
	body := m.View().Content
	if !strings.Contains(body, "Assessment: INSUFFICIENT_DATA") {
		t.Fatalf("mixed incarnation was analyzed: %s", body)
	}
}

func TestDetailsIgnoreBuildsForReplacedPID(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", StartTimeMs: 200}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.detailsOpen = true
	m.selectedPID = int64(p.PID)
	m.detailProcess = &p
	m.detailLoading = true
	next, _ := m.Update(detailsLoadedMsg{pid: 9, startMs: 100, builds: client.BuildsPayload{Builds: []client.BuildRecord{{FinalStatus: "SUCCESS"}}}})
	m = next.(Model)
	if !m.detailLoading || len(m.detailBuilds.Builds) != 0 {
		t.Fatalf("stale details result applied: loading=%v builds=%v", m.detailLoading, m.detailBuilds.Builds)
	}
}

func TestDetailsWideCommanderPanesAndLogTail(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 160, 80, true, &p
	m.detailLog = &logs.DaemonLog{PID: 9, GradleVersion: "8.0", Path: "/tmp/daemon.log"}
	m.detailTail = &logs.Tail{PID: 9, Lines: []string{"old line", "newest Gradle line"}}
	body := m.View().Content
	for _, want := range []string{"ATTRIBUTES", "RESOURCE TRENDS", "RECENT BUILDS", "GRADLE LOG", "Gradle version 8.0", "Log path       /tmp/daemon.log", "newest Gradle line"} {
		if !strings.Contains(body, want) {
			t.Fatalf("wide commander view missing %q: %s", want, body)
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if displayLen(line) > m.width {
			t.Fatalf("wide line exceeds width (%d): %q", m.width, line)
		}
	}

	m.detailLog = nil
	body = m.View().Content
	for _, want := range []string{"Gradle version n/a", "Log path       n/a"} {
		if !strings.Contains(body, want) {
			t.Fatalf("wide commander view missing unavailable metadata %q: %s", want, body)
		}
	}
}

func TestDetailsScrollsWithVisibleScrollbar(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 160, 20, true, &p
	lines := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("log line %02d", i))
	}
	m.detailTail = &logs.Tail{PID: 9, Lines: lines}

	before := m.View().Content
	if !strings.Contains(before, "░") && !strings.Contains(before, "█") {
		t.Fatalf("scrollbar missing from overflowing detail pane: %s", before)
	}
	next, _ := m.handleKey(tea.KeyPressMsg{Text: "down"})
	after := next.(Model).View().Content
	if before == after {
		t.Fatalf("down did not move the detail viewport")
	}
}

func TestFocusedGradleLogScrollsHorizontally(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 120, 20, true, &p
	m.detailTail = &logs.Tail{PID: 9, Lines: []string{"prefix that keeps the useful part beyond the visible pane and continues with the task name and arguments that need horizontal scrolling"}}

	next, _ := m.handleKey(tea.KeyPressMsg{Text: "tab"})
	m = next.(Model)
	next, _ = m.handleKey(tea.KeyPressMsg{Text: "shift+right"})
	scrolled := next.(Model)

	if scrolled.detailPane != detailPaneResources {
		t.Fatalf("tab did not move focus to resources before reaching log: %d", scrolled.detailPane)
	}
	next, _ = scrolled.handleKey(tea.KeyPressMsg{Text: "tab"})
	scrolled = next.(Model)
	next, _ = scrolled.handleKey(tea.KeyPressMsg{Text: "tab"})
	scrolled = next.(Model)
	if scrolled.detailPane != detailPaneLog {
		t.Fatalf("expected log pane focus, got %d", scrolled.detailPane)
	}

	before := scrolled.View().Content
	next, _ = scrolled.handleKey(tea.KeyPressMsg{Text: "shift+right"})
	scrolled = next.(Model)
	if scrolled.detailPaneHorizontalScroll[detailPaneLog] == 0 {
		t.Fatal("horizontal scroll did not advance for the focused Gradle log")
	}
	if before == scrolled.View().Content {
		t.Fatal("horizontal scroll did not change the rendered log")
	}
}

func TestDetailsPanesKeepStableColumnAlignment(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	for _, width := range []int{120, 160} {
		m := NewModel(Config{Now: fixedNow, NoColor: true})
		m.width, m.height, m.detailsOpen, m.detailProcess = width, 24, true, &p
		m.detailTail = &logs.Tail{PID: 9, Lines: []string{"first log line", "second log line"}}
		for _, line := range strings.Split(m.View().Content, "\n") {
			if strings.Contains(line, "│") && displayLen(line) != width {
				t.Fatalf("width=%d detail row has unstable width %d: %q", width, displayLen(line), line)
			}
		}
	}
}

func TestDetailsWideLayoutSplitsResourceAndBuildPanes(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 160, 30, true, &p
	m.detailBuilds = client.BuildsPayload{Builds: []client.BuildRecord{{FinalStatus: "SUCCESS", ProjectPath: "/project"}}}
	m.detailTail = &logs.Tail{PID: 9, Lines: []string{"daemon log"}}
	body := m.View().Content
	if strings.Count(body, "RESOURCE TRENDS") != 1 || strings.Count(body, "RECENT BUILDS") != 1 {
		t.Fatalf("resource/build sections were not split into separate panes: %s", body)
	}
	if !strings.Contains(body, "╔") {
		t.Fatalf("active pane cursor missing: %s", body)
	}
	next, _ := m.handleKey(tea.KeyPressMsg{Text: "tab"})
	focused := next.(Model)
	if focused.detailPane != detailPaneResources {
		t.Fatalf("tab did not move the active detail pane")
	}
	next, _ = focused.handleKey(tea.KeyPressMsg{Text: "down"})
	focused = next.(Model)
	next, _ = focused.handleKey(tea.KeyPressMsg{Text: "tab"})
	focused = next.(Model)
	if focused.detailPane != detailPaneBuilds {
		t.Fatalf("second tab did not focus the builds pane")
	}
	next, _ = focused.handleKey(tea.KeyPressMsg{Text: "down"})
	focused = next.(Model)
	next, _ = focused.handleKey(tea.KeyPressMsg{Text: "shift+tab"})
	focused = next.(Model)
	if focused.detailPane != detailPaneResources || focused.detailScroll != 1 {
		t.Fatalf("pane-local scroll position was not restored: pane=%d offset=%d", focused.detailPane, focused.detailScroll)
	}
}

func TestDetailsActivePaneUsesColorWhenEnabled(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow})
	m.width, m.height, m.detailsOpen, m.detailProcess = 160, 30, true, &p
	if !strings.Contains(m.View().Content, "\x1b[") {
		t.Fatalf("active pane did not emit terminal styling when color is enabled")
	}
}

func TestDetailsColoredBuildsPaneKeepsTerminalWidth(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow})
	m.width, m.height, m.detailsOpen, m.detailProcess = 160, 30, true, &p
	m.detailBuilds = client.BuildsPayload{Builds: []client.BuildRecord{{FinalStatus: "SUCCESS", ProjectPath: "/project"}}}
	m.detailTail = &logs.Tail{PID: 9, Lines: []string{"daemon log"}}
	next, _ := m.handleKey(tea.KeyPressMsg{Text: "tab"})
	m = next.(Model)
	next, _ = m.handleKey(tea.KeyPressMsg{Text: "tab"})
	m = next.(Model)
	if m.detailPane != detailPaneBuilds {
		t.Fatalf("expected builds pane to be active, got %d", m.detailPane)
	}
	for _, line := range strings.Split(m.View().Content, "\n") {
		if strings.Contains(line, "RECENT BUILDS") && strings.Contains(line, "…") {
			t.Fatalf("active builds pane was truncated: %q", line)
		}
		if got := displayLen(ansiEscape.ReplaceAllString(line, "")); got > m.width {
			t.Fatalf("colored builds pane line exceeds width %d: %d: %q", m.width, got, line)
		}
	}
}

func TestDetailsRefreshKeyReloadsOpenProcess(t *testing.T) {
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true, Client: client.New("/tmp/missing-daemonitor.sock")})
	m.width, m.height, m.detailsOpen, m.detailProcess = 80, 20, true, &p
	m.detailLoading = false
	next, cmd := m.handleKey(tea.KeyPressMsg{Text: "r"})
	refreshed := next.(Model)
	if cmd == nil || !refreshed.detailLoading {
		t.Fatalf("r should refresh the open detail view: loading=%v cmd=%v", refreshed.detailLoading, cmd != nil)
	}
}

func TestDetailsHideGradleOnlyPanelsForNonDaemons(t *testing.T) {
	for _, processType := range []string{"KOTLIN_DAEMON", "GRADLE_WORKER"} {
		p := model.Process{PID: 9, Type: processType, StartTimeMs: 100}
		m := NewModel(Config{Now: fixedNow, NoColor: true})
		m.width, m.height, m.detailsOpen, m.detailProcess = 100, 30, true, &p
		m.detailBuilds = client.BuildsPayload{Builds: []client.BuildRecord{{FinalStatus: "SUCCESS"}}}
		m.detailTail = &logs.Tail{PID: 9, Lines: []string{"should be hidden"}}
		body := m.View().Content
		if strings.Contains(body, "RECENT BUILDS") || strings.Contains(body, "GRADLE LOG") || strings.Contains(body, "should be hidden") {
			t.Fatalf("%s rendered Gradle-only panels: %s", processType, body)
		}
		m.detailScroll = 1000
		body = m.View().Content
		if !strings.Contains(body, "RESOURCE TRENDS") {
			t.Fatalf("%s omitted resource trends: %s", processType, body)
		}
	}
}

func TestBazelServerEmptyBuildsHonesty(t *testing.T) {
	p := model.Process{PID: 11, Type: "BAZEL_SERVER", StartTimeMs: 100, ProjectPath: strPtr("/tmp/ws")}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 140, 40, true, &p
	body := m.View().Content
	if !strings.Contains(body, "No Bazel builds captured yet.") || !strings.Contains(body, "No command.profile.gz or BEP.") {
		t.Fatalf("missing honest empty copy: %s", body)
	}
	if !strings.Contains(body, "BAZEL LOG") {
		t.Fatalf("bazel details should show bazel log pane: %s", body)
	}
	if strings.Contains(body, "GRADLE LOG") || strings.Contains(body, "should be hidden") {
		t.Fatalf("bazel details should not show gradle log: %s", body)
	}
}

func TestDetailsTitleUsesBazelServerLabel(t *testing.T) {
	gradle := model.Process{PID: 10, Type: "GRADLE_DAEMON", Name: "gradle", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 120, 30, true, &gradle
	if body := m.View().Content; !strings.Contains(body, "GRADLE DAEMON / PROCESS DETAILS") {
		t.Fatalf("gradle title missing: %s", body)
	}
	if body := m.View().Content; strings.Contains(body, "GRADLE COMMANDER CENTER") {
		t.Fatalf("gradle details still uses retired commander-center branding: %s", body)
	}
	bazel := model.Process{PID: 11, Type: "BAZEL_SERVER", Name: "bazel", StartTimeMs: 100, ProjectPath: strPtr("/tmp/ws")}
	m.detailProcess = &bazel
	body := m.View().Content
	if !strings.Contains(body, "BAZEL SERVER / PROCESS DETAILS") {
		t.Fatalf("bazel title missing: %s", body)
	}
	if strings.Contains(body, "GRADLE COMMANDER CENTER") || strings.Contains(body, "GRADLE DAEMON / PROCESS DETAILS") {
		t.Fatalf("bazel details still shows gradle title: %s", body)
	}
}

func TestFormatRowUsesLiveHeapValues(t *testing.T) {
	used := int64(512)
	committed := int64(1024)
	p := model.Process{PID: 9, HeapUsedMB: &used, HeapCommittedMB: &committed}
	row := formatRowStyled(p, columnSet{ids: []columnID{colHeapUsed, colHeapCmt}}, fixedNow().UnixMilli(), true, false)
	if !strings.Contains(row, "512 MB") || !strings.Contains(row, "1 GB") {
		t.Fatalf("row=%q missing live heap values", row)
	}
}

func TestFormatRowIncludesExtendedColumns(t *testing.T) {
	threads, used, max := int64(12), int64(512), int64(1024)
	row := formatRowStyled(model.Process{ThreadCount: &threads, HeapUsedMB: &used, HeapMaxMB: &max, MetaspaceUsedMB: &used}, columnSet{ids: []columnID{colThreads, colHeapPercent, colMetaspace}}, fixedNow().UnixMilli(), true, false)
	for _, want := range []string{"12", "50.0%", "512 MB"} {
		if !strings.Contains(row, want) {
			t.Fatalf("row=%q missing %q", row, want)
		}
	}
}

func TestDetailsShowExtendedMetricsAndUnavailableValues(t *testing.T) {
	threads, used, max := int64(12), int64(512), int64(1024)
	p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Runtime: model.RuntimeJVM, ThreadCount: &threads, HeapUsedMB: &used, HeapMaxMB: &max, MetaspaceUsedMB: &used}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 120, 80, true, &p
	body := m.View().Content
	for _, want := range []string{"Threads", "Heap %", "Metaspace used", "Virtual memory", "Disk read", "Young GC time", "Java version", "n/a"} {
		if !strings.Contains(body, want) {
			t.Fatalf("details missing %q: %s", want, body)
		}
	}
}

func TestDetailsPrioritizesOperatorSectionsBeforeCollectionCapabilities(t *testing.T) {
	for _, width := range []int{160, 120, 100} {
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			p := model.Process{PID: 9, Type: "GRADLE_DAEMON", Name: "gradle"}
			m := NewModel(Config{Now: fixedNow, NoColor: true})
			m.width, m.height, m.detailsOpen, m.detailProcess = width, 120, true, &p
			body := m.View().Content

			positions := make([]int, 0, 4)
			for _, section := range []string{"Identity", "JVM / memory", "Diagnostics", "COLLECTION CAPABILITIES"} {
				position := strings.Index(body, section)
				if position < 0 {
					t.Fatalf("details missing %q: %s", section, body)
				}
				positions = append(positions, position)
			}
			for i := 1; i < len(positions); i++ {
				if positions[i-1] >= positions[i] {
					t.Fatalf("details sections out of order: %v in %s", positions, body)
				}
			}
		})
	}
}

func TestDetailsShowOptionalTelemetryAndKeepZeroDistinctFromUnavailable(t *testing.T) {
	zero := int64(0)
	cpu := 0.0
	compiled, failed, invalid := int64(4123), int64(7), int64(2)
	compilationSeconds := 48.125
	p := model.Process{
		PID: 9, Type: "GRADLE_DAEMON", YoungGCCount: &zero, HeapUsedMB: &zero, SampledAtMs: 2,
		MemoryPools: []model.JVMMemoryPool{{Name: "G1 Eden Space", Used: model.JVMRawValue{Value: 12, Unit: "M"}, Committed: model.JVMRawValue{Value: 24, Unit: "M"}}},
		CodeCache:   []model.JVMMemoryPool{{Name: "non-nmethods", Used: model.JVMRawValue{Value: 1.5, Unit: "M"}, Max: model.JVMRawValue{Value: 8, Unit: "M"}, Peak: &model.JVMRawValue{Value: 2, Unit: "M"}}},
		JIT:         &model.JITMetrics{CompiledCount: &compiled, FailedCount: &failed, InvalidCount: &invalid, CompilationTimeSeconds: &compilationSeconds},
	}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 80, 140, true, &p
	m.detailHost = telemetry.HostMetrics{
		LogicalProcessors: telemetry.IntMetric{Availability: telemetry.Available, Value: &zero},
		CPUUsagePercent:   telemetry.RealMetric{Availability: telemetry.Available, Value: &cpu},
		MemoryUsedBytes:   telemetry.IntMetric{Availability: telemetry.Available, Value: &zero},
	}
	body := m.View().Content
	for _, want := range []string{
		"OS ACTIVITY", "NATIVE MEMORY", "JVM MEMORY POOLS", "GC COUNTERS / RATES", "JIT / CODE CACHE",
		"PROCESS LIFECYCLE", "HOST RESOURCE CONTEXT", "COLLECTION CAPABILITIES",
		"Young count    0", "CPUs           0", "CPU usage      0.0%", "Memory used    0 MB",
		"Other pools    G1 Eden Space 12M/24M",
		"Code cache     non-nmethods 1.5M/n/a (max 8M) (peak 2M)",
		"Compilation    4123 compiled, 7 failed, 2 invalid, 48.125 s",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("details missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "Heap used      n/a") || strings.Contains(body, "Young count    n/a") {
		t.Fatalf("zero-valued metrics were rendered unavailable: %s", body)
	}
	if strings.Contains(body, "\x1b[") {
		t.Fatalf("--no-color emitted ANSI in optional details: %q", body)
	}

	p.MemoryPools = nil
	p.CodeCache = nil
	p.JIT = nil
	m.detailProcess = &p
	body = m.View().Content
	for _, want := range []string{"Other pools    n/a", "Compilation    n/a", "Code cache     n/a"} {
		if !strings.Contains(body, want) {
			t.Fatalf("details missing unavailable value %q: %s", want, body)
		}
	}
}

func TestDetailsShowOSActivityWithMixedAvailability(t *testing.T) {
	minor, voluntary, cpuUser, cpuTotal, cores := int64(12), int64(0), 1.25, 4.5, 2.0
	p := model.Process{
		PID:                      9,
		MinorPageFaults:          &minor,
		VoluntaryContextSwitches: &voluntary,
		CPUUserSecondsTotal:      &cpuUser,
		CPUTotalSecondsTotal:     &cpuTotal,
		CPUCoresUsed:             &cores,
	}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 100, 80, true, &p
	body := m.View().Content
	for _, want := range []string{
		"OS ACTIVITY",
		"Resource scope n/a",
		"Page faults    minor 12 / major n/a",
		"Context switch voluntary 0 / involuntary n/a",
		"CPU seconds    user 1.2 s / system n/a / total 4.5 s",
		"CPU cores      2.0",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("details missing %q: %s", want, body)
		}
	}
}

func TestDetailsShowNativeMemoryMetricsInTelemetry(t *testing.T) {
	p := model.Process{
		PID:                    9,
		ResidentBytes:          int64Ptr(1536),
		VirtualBytes:           int64Ptr(2 * 1024 * 1024),
		PrivateCommittedBytes:  int64Ptr(3 * 1024 * 1024 * 1024),
		ProportionalBytes:      int64Ptr(6),
		PhysicalFootprintBytes: int64Ptr(1024),
		SwapBytes:              int64Ptr(0),
		PeakResidentBytes:      int64Ptr(4 * 1024 * 1024),
	}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 120, 80, true, &p

	body := m.View().Content
	for _, want := range []struct{ label, value string }{
		{"NATIVE MEMORY", ""},
		{"Resident", "1.5 KB"},
		{"Virtual", "2 MB"},
		{"Private committed", "3 GB"},
		{"Proportional (PSS)", "6 B"},
		{"Physical footprint", "1 KB"},
		{"Swap", "0 B"},
		{"Peak resident", "4 MB"},
	} {
		if want.value == "" {
			if !strings.Contains(body, want.label) {
				t.Fatalf("native memory details missing %q: %s", want.label, body)
			}
			continue
		}
		found := false
		for _, line := range strings.Split(body, "\n") {
			if strings.Contains(line, want.label) && strings.Contains(line, want.value) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("native memory details missing %q=%q: %s", want.label, want.value, body)
		}
	}
}

func TestDetailsShowNativeMemoryUnavailableAsNA(t *testing.T) {
	p := model.Process{PID: 9}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height, m.detailsOpen, m.detailProcess = 120, 80, true, &p

	body := m.View().Content
	if !strings.Contains(body, "NATIVE MEMORY") {
		t.Fatalf("native memory section missing: %s", body)
	}
	for _, label := range []string{"Resident", "Virtual", "Private committed", "Proportional (PSS)", "Physical footprint", "Swap", "Peak resident"} {
		found := false
		for _, line := range strings.Split(body, "\n") {
			if strings.Contains(line, label) && strings.Contains(line, "n/a") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("native memory field %q was not unavailable: %s", label, body)
		}
	}
}

func TestFormatRowIncludesGarbageCollector(t *testing.T) {
	gc := "G1"
	row := formatRowStyled(model.Process{GC: &gc}, columnSet{ids: []columnID{colGC}}, fixedNow().UnixMilli(), true, false)
	if !strings.Contains(row, "G1") {
		t.Fatalf("row=%q missing GC type", row)
	}
}

func TestFormatRowIncludesGCTimeColumns(t *testing.T) {
	young, total := 1.234, 7.035
	row := formatRowStyled(model.Process{YoungGCTimeSeconds: &young, TotalGCTimeSeconds: &total}, columnSet{ids: []columnID{colYoungGCTime, colTotalGCTime}}, fixedNow().UnixMilli(), true, false)
	if !strings.Contains(row, "1.234 s") || !strings.Contains(row, "7.035 s") {
		t.Fatalf("row=%q missing GC times", row)
	}
	row = formatRowStyled(model.Process{}, columnSet{ids: []columnID{colYoungGCTime, colTotalGCTime}}, fixedNow().UnixMilli(), true, false)
	if !strings.Contains(row, "—") {
		t.Fatalf("row=%q missing unavailable GC time", row)
	}
}

func TestFormatRowIncludesProcessSignals(t *testing.T) {
	p := model.Process{PID: 9, RSSMemoryMB: render.MemoryCritMB, Automated: true}
	row := formatRowStyled(p, columnSet{ids: []columnID{colType, colPID, colRSS, colProject}}, fixedNow().UnixMilli(), true, false)
	if !strings.Contains(row, "CRIT MEM") || !strings.Contains(row, "AUTOMATED") {
		t.Fatalf("row=%q missing process signals", row)
	}
}

func TestFormatRowKeepsTableColumnsAlignedWithMemorySignal(t *testing.T) {
	cols := columnSet{ids: []columnID{colType, colPID, colRSS, colProject}}
	row := formatRowStyled(model.Process{PID: 9, Type: "GRADLE_DAEMON", RSSMemoryMB: render.MemoryWarnMB}, cols, fixedNow().UnixMilli(), true, false)

	if !strings.HasPrefix(row, "Gradle daemon") {
		t.Fatalf("memory signal shifted table columns: row=%q", row)
	}
	if strings.Index(row, "HIGH MEM") < strings.Index(row, "Gradle daemon") {
		t.Fatalf("memory signal should follow table cells: row=%q", row)
	}
}

func TestSmallTerminalMessage(t *testing.T) {
	m := NewModel(Config{Now: fixedNow})
	m.width, m.height = 20, 5
	if !strings.Contains(m.View().Content, "enlarge") {
		t.Fatal("expected enlarge message")
	}
}

func TestNoColorRemovesAllANSIFromTable(t *testing.T) {
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	m.width, m.height = 100, 20
	m.connected = true
	cpu := 92.0
	m.applySnapshot(model.Snapshot{SampledAtMs: fixedNow().UnixMilli(), Processes: []model.Process{{PID: 9, Type: "GRADLE_DAEMON", RSSMemoryMB: 5_000, CPUPercent: &cpu, Automated: true}}})
	if strings.Contains(m.View().Content, "\x1b[") {
		t.Fatalf("--no-color emitted ANSI: %q", m.View().Content)
	}
}

func TestColoredRowsUseSemanticANSI(t *testing.T) {
	row := formatRowStyled(model.Process{PID: 9, Type: "GRADLE_DAEMON", RSSMemoryMB: 5_000, Automated: true}, columnSet{ids: []columnID{colType, colPID, colRSS}}, fixedNow().UnixMilli(), false, false)
	if !strings.Contains(row, "\x1b[") {
		t.Fatalf("expected semantic row colors: %q", row)
	}
}

func TestRSSTrendIsCompactAndTracksRange(t *testing.T) {
	trend := rssTrend([]model.Process{
		{PID: 9, RSSMemoryMB: 100},
		{PID: 9, RSSMemoryMB: 200},
		{PID: 9, RSSMemoryMB: 150},
		{PID: 10, RSSMemoryMB: 999},
	}, 9)
	if trend != "▁█▄  100 MB–200 MB" {
		t.Fatalf("trend=%q", trend)
	}
	if strings.Contains(trend, "999 MB") {
		t.Fatalf("trend included another PID: %q", trend)
	}
}

type terminateCall struct {
	pid         int32
	startTimeMs int64
}

func recordingTerminate(calls *[]terminateCall, failPIDs ...int32) TerminateFunc {
	return func(_ context.Context, pid int32, startTimeMs int64) error {
		*calls = append(*calls, terminateCall{pid: pid, startTimeMs: startTimeMs})
		for _, fail := range failPIDs {
			if fail == pid {
				return errString("operation not permitted")
			}
		}
		return nil
	}
}

func killTestModel(calls *[]terminateCall, failPIDs ...int32) Model {
	m := NewModel(Config{Now: fixedNow, NoColor: true, Terminate: recordingTerminate(calls, failPIDs...)})
	m.width, m.height = 100, 24
	m.connected = true
	m.applySnapshot(model.Snapshot{
		SampledAtMs: 1,
		Processes: []model.Process{
			{PID: 1, Type: "GRADLE_DAEMON", RSSMemoryMB: 30, StartTimeMs: 1001},
			{PID: 2, Type: "KOTLIN_DAEMON", RSSMemoryMB: 20, StartTimeMs: 1002},
			{PID: 3, Type: "GRADLE_WORKER", RSSMemoryMB: 10, StartTimeMs: 1003},
		},
	})
	return m
}

func press(t *testing.T, m Model, code rune) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: code}))
	return next.(Model), cmd
}

func TestKillSelectedRequiresConfirmationAndTargetsSelectedProcess(t *testing.T) {
	var calls []terminateCall
	m := killTestModel(&calls)
	m.selectedPID = 2

	m, cmd := press(t, m, 'x')
	if cmd != nil || len(calls) != 0 {
		t.Fatalf("x must only prompt; calls=%v", calls)
	}
	if m.pendingKill == nil || len(m.pendingKill.targets) != 1 || m.pendingKill.targets[0].PID != 2 {
		t.Fatalf("pending kill=%+v want pid 2", m.pendingKill)
	}
	if body := m.View().Content; !strings.Contains(body, "Kill Kotlin daemon pid 2") || !strings.Contains(body, "y confirm") {
		t.Fatalf("missing confirmation prompt: %s", body)
	}

	m, cmd = press(t, m, 'y')
	if cmd == nil || !m.killing || m.pendingKill != nil {
		t.Fatalf("y should start kill: killing=%v pending=%v", m.killing, m.pendingKill)
	}
	next, refresh := m.Update(cmd())
	m = next.(Model)
	if len(calls) != 1 || calls[0] != (terminateCall{pid: 2, startTimeMs: 1002}) {
		t.Fatalf("terminate calls=%v want pid 2 with start time", calls)
	}
	if m.killing || m.noticeError || !strings.Contains(m.notice, "pid 2") {
		t.Fatalf("unexpected notice=%q error=%v killing=%v", m.notice, m.noticeError, m.killing)
	}
	if refresh == nil {
		t.Fatal("expected snapshot refresh after kill")
	}
}

func TestKillAllFreezesTargetsAndReportsFailures(t *testing.T) {
	var calls []terminateCall
	m := killTestModel(&calls, 3)

	m, _ = press(t, m, 'X')
	if m.pendingKill == nil || !m.pendingKill.all {
		t.Fatalf("X should prompt for kill all: %+v", m.pendingKill)
	}
	if body := m.View().Content; !strings.Contains(body, "Kill all 3 recorded processes") {
		t.Fatalf("missing kill-all prompt: %s", body)
	}
	// A refresh while the prompt is open must not change what was confirmed.
	m.applySnapshot(model.Snapshot{SampledAtMs: 2, Processes: []model.Process{{PID: 99, RSSMemoryMB: 1}}})

	m, cmd := press(t, m, 'y')
	next, _ := m.Update(cmd())
	m = next.(Model)
	if len(calls) != 3 || calls[0].pid != 1 || calls[1].pid != 2 || calls[2].pid != 3 {
		t.Fatalf("terminate calls=%v want pids 1,2,3", calls)
	}
	if !m.noticeError || !strings.Contains(m.notice, "2 of 3") || !strings.Contains(m.notice, "pid 3: operation not permitted") {
		t.Fatalf("unexpected failure notice=%q", m.notice)
	}
	if body := m.View().Content; !strings.Contains(body, "pid 3: operation not permitted") {
		t.Fatalf("failure notice not rendered: %s", body)
	}
}

func TestKillPromptCancelsOnOtherKey(t *testing.T) {
	var calls []terminateCall
	m := killTestModel(&calls)

	m, _ = press(t, m, 'X')
	m, cmd := press(t, m, 'n')
	if cmd != nil || len(calls) != 0 || m.pendingKill != nil {
		t.Fatalf("cancel should not kill: calls=%v pending=%v", calls, m.pendingKill)
	}
	if !strings.Contains(m.View().Content, "Kill cancelled") {
		t.Fatalf("missing cancel notice: %s", m.View().Content)
	}

	m, _ = press(t, m, 'x')
	m, cmd = press(t, m, 'q')
	if cmd != nil || len(calls) != 0 {
		t.Fatal("q while confirming should cancel, not quit or kill")
	}
}

func TestKillKeysIgnoredWithoutProcesses(t *testing.T) {
	var calls []terminateCall
	m := NewModel(Config{Now: fixedNow, Terminate: recordingTerminate(&calls)})
	m.connected = true
	m.applySnapshot(model.Snapshot{SampledAtMs: 1})
	for _, key := range []rune{'x', 'X'} {
		m, _ = press(t, m, key)
		if m.pendingKill != nil {
			t.Fatalf("%c prompted with no processes", key)
		}
	}
}

func TestKillPromptFitsNarrowTerminal(t *testing.T) {
	var calls []terminateCall
	m := killTestModel(&calls)
	m.width, m.height = 40, 10
	m, _ = press(t, m, 'x')
	for _, line := range strings.Split(m.View().Content, "\n") {
		if displayLen(line) > m.width {
			t.Fatalf("line exceeds width (%d): %q", displayLen(line), line)
		}
	}
}

func fixedNow() time.Time {
	return time.Unix(1_700_000_000, 0).UTC()
}

func pids(ps []model.Process) []int32 {
	out := make([]int32, len(ps))
	for i, p := range ps {
		out[i] = p.PID
	}
	return out
}

func strPtr(s string) *string { return &s }

func int64Ptr(v int64) *int64 { return &v }

type errString string

func (e errString) Error() string { return string(e) }

func displayLen(s string) int {
	return displaywidth.String(s)
}

func TestEscapeResetsAllDetailScrollState(t *testing.T) {
	m := NewModel(Config{Now: fixedNow, Client: client.New("/tmp/missing-daemonitor.sock")})
	m.applySnapshot(model.Snapshot{SampledAtMs: 1, Processes: []model.Process{{PID: 42, Type: "GRADLE_DAEMON"}}})
	m.detailsOpen = true
	m.detailPane = detailPaneLog
	m.detailScroll = 7
	m.detailPaneScroll[detailPaneLog] = 7
	m.detailPaneScrolled[detailPaneLog] = true
	m.detailPaneHorizontalScroll[detailPaneLog] = 16
	next, _ := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := next.(Model)
	if got.detailsOpen || got.detailPane != detailPaneAttributes || got.detailScroll != 0 || got.detailPaneScroll != [4]int{} || got.detailPaneScrolled != [4]bool{} || got.detailPaneHorizontalScroll != [4]int{} {
		t.Fatalf("detail scroll state survived escape: %+v", got.detailPaneHorizontalScroll)
	}
	next, cmd := got.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	reopened := next.(Model)
	if !reopened.detailsOpen || !reopened.detailLoading || reopened.detailProcess == nil || reopened.detailProcess.PID != 42 || cmd == nil {
		t.Fatal("reopening detail did not start a fresh load")
	}
}

func TestMemorySparklineKeepsWidthAndFlatSeriesBehavior(t *testing.T) {
	if got := memorySparkline(nil, 80); got != "n/a" {
		t.Fatal(got)
	}
	if got := memorySparkline([]int64{5, 5, 5}, 80); got != "▁▁▁" {
		t.Fatal(got)
	}
	values := []int64{0, 0, 1, 2, 3, 4, 5, 6, 7, 8}
	if got := memorySparkline(values, 40); got != "▁▂▃▄▅▆▇█" {
		t.Fatal(got)
	}
}

func TestNativeDetailsFootprintTrendPreservesGaps(t *testing.T) {
	p := model.Process{PID: 9, Type: "XCODE_BUILD", StartTimeMs: 100}
	m := NewModel(Config{Now: fixedNow, NoColor: true})
	low, high := int64(100*1024*1024), int64(300*1024*1024)
	for i, footprint := range []*int64{&low, nil, &high} {
		m.detailHistory = append(m.detailHistory, model.Process{PID: 9, StartTimeMs: 100, SampledAtMs: int64(i+1) * 1000, RSSMemoryMB: 50, PhysicalFootprintBytes: footprint})
	}
	body := strings.Join(detailResources(m, p, 100), "\n")
	if !strings.Contains(body, "Footprint ▁·█") || strings.Contains(body, "Heap") {
		t.Fatalf("native footprint trend missing or gaps lost: %s", body)
	}
	m.width, m.height, m.detailsOpen, m.detailProcess = 100, 35, true, &p
	m.detailScroll = 1000
	body = m.View().Content
	if !strings.Contains(body, "Footprint ▁·█") || !strings.Contains(body, "RSS") {
		t.Fatalf("selected native details do not render both memory signals: %s", body)
	}
	for _, line := range strings.Split(body, "\n") {
		if displayLen(line) > m.width {
			t.Fatalf("detail line exceeds width: %q", line)
		}
	}
	m.detailHistory = m.detailHistory[:2]
	body = strings.Join(detailResources(m, p, 100), "\n")
	if !strings.Contains(body, "Footprint  n/a") {
		t.Fatalf("one footprint sample must stay unavailable: %s", body)
	}
	p.Type = "GRADLE_DAEMON"
	if body = strings.Join(detailResources(m, p, 100), "\n"); strings.Contains(body, "Footprint") || !strings.Contains(body, "Heap  n/a") {
		t.Fatalf("JVM heap behavior changed: %s", body)
	}
}
