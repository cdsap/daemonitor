package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestLifecycleLargeHistoryStaysFilteredAndBounded(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "large.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	const (
		host      = "host-a"
		otherHost = "host-b"
		pid       = int32(7)
		createMs  = int64(500)
		start     = int64(10_000_000)
		samplesN  = 20000
		noiseN    = 5000
	)
	last := start + int64(samplesN-1)*1000
	gapAt := start + 1000*1000
	gapUntil := gapAt + model.LifecycleGapThresholdMs + 5000
	// The matching lane's last sample is past the gap. Noise ends before the window.
	if err := insertInstances(s, host, noiseN, start-10_000_000, start-1); err != nil {
		t.Fatal(err)
	}
	if err := insertInstances(s, otherHost, noiseN, start, last); err != nil {
		t.Fatal(err)
	}
	if err := insertInstance(s, host, pid, createMs, "GRADLE_DAEMON", start, last+gapUntil-gapAt); err != nil {
		t.Fatal(err)
	}
	if err := insertInstance(s, host, 8, 800, "GRADLE_DAEMON", start, last); err != nil {
		t.Fatal(err)
	}
	if err := insertSamples(s, host, pid, createMs, "GRADLE", start, samplesN, gapAt, gapUntil); err != nil {
		t.Fatal(err)
	}
	if err := insertSamples(s, host, 8, 800, "BAZEL", start, 1000, 0, 0); err != nil {
		t.Fatal(err)
	}

	until := last + gapUntil - gapAt + 1
	started := time.Now()
	lanes, err := s.LifecycleLanes(LifecycleFilter{
		HostID: host, SinceMs: start, UntilMs: until, Limit: 10, PID: pid, Ecosystem: "gradle",
	})
	elapsed := time.Since(started)
	t.Logf("filtered lifecycle query=%s rows=%d", elapsed, samplesN+noiseN*2)
	if err != nil {
		t.Fatal(err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("lifecycle query took %s", elapsed)
	}
	if len(lanes) != 1 {
		t.Fatalf("lanes=%d", len(lanes))
	}
	lane := lanes[0]
	if lane.HostID != host || lane.PID != pid || lane.CreateTimeMs != createMs || lane.FirstObservedMs != start {
		t.Fatalf("lane identity changed: %+v", lane)
	}
	if lane.CreateTimeMs == lane.FirstObservedMs || lane.ExitTimeMs != nil {
		t.Fatalf("exit or create time was invented: %+v", lane)
	}
	if len(lane.Gaps) != 1 || lane.Gaps[0].State != "unknown" || lane.Gaps[0].FromMs != gapAt {
		t.Fatalf("gaps=%+v", lane.Gaps)
	}
	if lane.Ecosystem != "GRADLE" {
		t.Fatalf("ecosystem=%s", lane.Ecosystem)
	}

	missed, err := s.LifecycleLanes(LifecycleFilter{HostID: host, SinceMs: start, UntilMs: until, Limit: 10, PID: 99})
	if err != nil || len(missed) != 0 {
		t.Fatalf("unobserved lanes=%d err=%v", len(missed), err)
	}
	_, err = s.LifecycleLanes(LifecycleFilter{HostID: host, SinceMs: start, UntilMs: until, Limit: 1})
	if err != ErrLifecycleOverflow {
		t.Fatalf("overflow err=%v", err)
	}
}

func insertInstances(s *Store, host string, n int, first, last int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO process_instances(
		id, host_id, pid, create_time_ms, process_type, command_line, first_observed_ms, last_observed_ms)
		VALUES (?, ?, ?, ?, 'GRADLE_DAEMON', '', ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for i := 1; i <= n; i++ {
		pid := int32(1000 + i)
		create := int64(i)
		if _, err := stmt.Exec(ProcessInstanceID(host, pid, create), host, pid, create, first, last); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func insertInstance(s *Store, host string, pid int32, create int64, processType string, first, last int64) error {
	_, err := s.db.Exec(`INSERT INTO process_instances(
		id, host_id, pid, create_time_ms, process_type, command_line, first_observed_ms, last_observed_ms)
		VALUES (?, ?, ?, ?, ?, '', ?, ?)`,
		ProcessInstanceID(host, pid, create), host, pid, create, processType, first, last)
	return err
}

func insertSamples(s *Store, host string, pid int32, create int64, ecosystem string, start int64, n int, gapAt, gapUntil int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO process_samples(
		timestamp, host_id, pid, process_type, command_line, rss_memory_mb, status, start_time_ms, build_system)
		VALUES (?, ?, ?, 'GRADLE_DAEMON', '', 1, 'R', ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	shift := int64(0)
	for i := 0; i < n; i++ {
		ts := start + int64(i)*1000
		if gapAt > 0 && ts > gapAt {
			shift = gapUntil - gapAt
		}
		if _, err := stmt.Exec(ts+shift, host, pid, create, ecosystem); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}
