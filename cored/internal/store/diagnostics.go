package store

import "database/sql"

// DiagnosticSample is one stored observation for a single incarnation.
// HostID is the value persisted with the row, never the collector's current host.
type DiagnosticSample struct {
	ObservedAtMs    int64
	HostID          string
	PID             int64
	CreateTimeMs    int64
	RSSMB           sql.NullInt64
	HeapUsedMB      sql.NullInt64
	HeapCommittedMB sql.NullInt64
	HeapSampledAtMs sql.NullInt64
	HeapAvailable   sql.NullInt64
	TotalGCCount    sql.NullInt64
	CPUPercent      sql.NullFloat64
	JavaVersion     sql.NullString
	JavaVMName      sql.NullString
}

// DiagnosticSamples returns at most limit rows inside the closed window.
// Callers pass limit+1 when they need to detect overflow without truncating.
func (s *Store) DiagnosticSamples(hostID string, pid, createTimeMs, sinceMs, untilMs int64, limit int) ([]DiagnosticSample, error) {
	if limit < 1 {
		return nil, sql.ErrNoRows
	}
	rows, err := s.db.Query(`
SELECT timestamp, host_id, pid, start_time_ms, rss_memory_mb, heap_used_mb, heap_committed_mb,
       heap_sampled_at_ms, heap_available, total_gc_count, cpu_percent, java_version, java_vm_name
FROM process_samples
WHERE host_id = ? AND pid = ? AND start_time_ms = ? AND timestamp >= ? AND timestamp <= ?
ORDER BY timestamp ASC
LIMIT ?`, hostID, pid, createTimeMs, sinceMs, untilMs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DiagnosticSample{}
	for rows.Next() {
		var row DiagnosticSample
		if err := rows.Scan(
			&row.ObservedAtMs, &row.HostID, &row.PID, &row.CreateTimeMs, &row.RSSMB,
			&row.HeapUsedMB, &row.HeapCommittedMB, &row.HeapSampledAtMs, &row.HeapAvailable,
			&row.TotalGCCount, &row.CPUPercent, &row.JavaVersion, &row.JavaVMName,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
