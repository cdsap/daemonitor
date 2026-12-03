package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func retentionFixture(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "retention.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	old, now := time.Now().Add(-48*time.Hour).UnixMilli(), time.Now().UnixMilli()
	if err := st.InsertSnapshot(model.Snapshot{SampledAtMs: old, Processes: []model.Process{{PID: 42, Status: "R"}}}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "open", "recent"} {
		var ended any = old + 1
		if id == "open" {
			ended = nil
		}
		if id == "recent" {
			ended = now
		}
		if _, err := st.db.Exec(`INSERT INTO build_observation_sessions(session_id, started_at_ms, ended_at_ms) VALUES (?, ?, ?)`, id, old, ended); err != nil {
			t.Fatal(err)
		}
		if _, err := st.db.Exec(`INSERT INTO build_session_process_links(session_id,pid,process_type,association) VALUES (?,42,'XCODE_BUILD','confirmed')`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := st.db.Exec(`INSERT INTO observation_sessions(name,host_id,association,opened_at_ms,closed_at_ms) VALUES (?,'host','confirmed',?,?)`, id, old, ended); err != nil {
			t.Fatal(err)
		}
		if _, err := st.db.Exec(`INSERT INTO observation_session_processes(session_name,host_id,pid,start_time_ms) VALUES (?,'host',42,1)`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := st.db.Exec(`INSERT INTO observation_session_process_summaries(session_name,host_id,pid,start_time_ms,sample_count,first_rss_mb,peak_rss_mb,last_rss_mb,delta_rss_mb,association) VALUES (?,'host',42,1,1,1,1,1,0,'confirmed')`, id); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func TestRetentionPurgesBothSessionSchemasAndPreservesOpenAndRecentlyClosed(t *testing.T) {
	st := retentionFixture(t)
	if _, err := st.PurgeOlderThan(24 * time.Hour); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"build_observation_sessions", "build_session_process_links", "observation_sessions", "observation_session_processes", "observation_session_process_summaries"} {
		var count int
		if err := st.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 2 {
			t.Errorf("%s retained %d rows, want open and recently closed sessions only", table, count)
		}
	}
}

func TestRetentionFailureRollsBackSamplesAndSessions(t *testing.T) {
	st := retentionFixture(t)
	if _, err := st.db.Exec(`CREATE TRIGGER fail_retention BEFORE DELETE ON observation_sessions BEGIN SELECT RAISE(ABORT,'injected retention failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PurgeOlderThan(24 * time.Hour); err == nil {
		t.Fatal("purge reported success after session deletion failed")
	}
	if count, err := st.Count(); err != nil || count != 1 {
		t.Fatalf("sample deletion was not rolled back: count=%d err=%v", count, err)
	}
	var count int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM build_observation_sessions`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("session deletion was not rolled back: count=%d err=%v", count, err)
	}
}
