package store_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
	_ "modernc.org/sqlite"
)

func TestStorePersistsAndFiltersClassificationColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "classification.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	snap := model.Snapshot{
		SampledAtMs: 1000,
		Processes: []model.Process{
			{
				PID: 10, StartTimeMs: 100, Type: "KOTLIN_DAEMON",
				BuildSystem: model.BuildSystemGradle, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin,
				Status: "R", RSSMemoryMB: 400,
			},
			{
				PID: 20, StartTimeMs: 200, Type: "BAZEL_WORKER",
				BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin,
				Status: "R", RSSMemoryMB: 500,
			},
			{
				PID: 21, StartTimeMs: 201, Type: "BAZEL_WORKER",
				BuildSystem: model.BuildSystemBazel, Runtime: model.RuntimeNative, Toolchain: model.ToolchainSwift,
				Status: "R", RSSMemoryMB: 300,
			},
			{
				PID: 30, StartTimeMs: 300, Type: "KOTLIN_TOOLCHAIN",
				BuildSystem: model.BuildSystemAmper, Runtime: model.RuntimeJVM, Toolchain: model.ToolchainKotlin,
				Status: "R", RSSMemoryMB: 350,
			},
		},
	}
	if err := s.InsertSnapshot(snap); err != nil {
		t.Fatal(err)
	}

	bazelKotlin, err := s.HistoryFiltered(store.HistoryFilter{
		BuildSystem: "BAZEL",
		Toolchain:   "KOTLIN",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bazelKotlin) != 1 || bazelKotlin[0].PID != 20 {
		t.Fatalf("got %+v, want only PID 20", bazelKotlin)
	}
	if bazelKotlin[0].BuildSystem != model.BuildSystemBazel || bazelKotlin[0].Runtime != model.RuntimeJVM || bazelKotlin[0].Toolchain != model.ToolchainKotlin {
		t.Fatalf("unexpected classification: %+v", bazelKotlin[0])
	}

	nativeOnly, err := s.HistoryFiltered(store.HistoryFilter{Runtime: "NATIVE"})
	if err != nil {
		t.Fatal(err)
	}
	if len(nativeOnly) != 1 || nativeOnly[0].PID != 21 {
		t.Fatalf("got %+v, want only PID 21", nativeOnly)
	}
}

func TestStoreBackfillsLegacyRowsConservatively(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`
CREATE TABLE process_samples (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  timestamp INTEGER NOT NULL,
  host_id TEXT NOT NULL DEFAULT '',
  pid INTEGER NOT NULL,
  parent_pid INTEGER NOT NULL DEFAULT 0,
  process_type TEXT NOT NULL,
  command_line TEXT NOT NULL,
  working_directory TEXT,
  project_path TEXT,
  cpu_percent REAL,
  rss_memory_mb INTEGER NOT NULL,
  max_heap_mb INTEGER,
  status TEXT NOT NULL DEFAULT 'R',
  start_time_ms INTEGER NOT NULL DEFAULT 0,
  automated INTEGER NOT NULL DEFAULT 0
);
INSERT INTO process_samples(timestamp, pid, process_type, command_line, rss_memory_mb) VALUES
  (1000, 1, 'GRADLE_DAEMON', 'java GradleDaemon', 512),
  (1000, 2, 'KOTLIN_DAEMON', 'java KotlinCompileDaemon', 400),
  (1000, 3, 'KOTLIN_TOOLCHAIN', 'java org.jetbrains.amper.cli.MainKt', 300),
  (1000, 4, 'BAZEL_WORKER', 'worker --persistent_worker', 250),
  (1000, 5, 'XCODE_COMPILER', 'swiftc main.swift', 180);
`)
	if err != nil {
		t.Fatal(err)
	}
	raw.Close()

	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	rows, err := s.History(0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("got %d rows, want 5", len(rows))
	}
	byPID := map[int32]model.Process{}
	for _, r := range rows {
		byPID[r.PID] = r
	}
	assertRow := func(pid int32, bs model.BuildSystem, rt model.ProcessRuntime, tc model.Toolchain, rss int64) {
		t.Helper()
		p := byPID[pid]
		if p.BuildSystem != bs || p.Runtime != rt || p.Toolchain != tc || p.RSSMemoryMB != rss {
			t.Errorf("pid %d = (%s,%s,%s,rss=%d), want (%s,%s,%s,rss=%d)",
				pid, p.BuildSystem, p.Runtime, p.Toolchain, p.RSSMemoryMB, bs, rt, tc, rss)
		}
	}
	assertRow(1, model.BuildSystemGradle, model.RuntimeJVM, model.ToolchainUnknown, 512)
	assertRow(2, model.BuildSystemUnknown, model.RuntimeJVM, model.ToolchainKotlin, 400)
	assertRow(3, model.BuildSystemAmper, model.RuntimeJVM, model.ToolchainKotlin, 300)
	assertRow(4, model.BuildSystemBazel, model.RuntimeUnknown, model.ToolchainUnknown, 250)
	assertRow(5, model.BuildSystemXcode, model.RuntimeNative, model.ToolchainUnknown, 180)
}
