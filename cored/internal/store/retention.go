package store

import (
	"database/sql"
	"fmt"
	"time"
)

func (s *Store) PurgeOlderThan(retention time.Duration) (int64, error) {
	cutoff := time.Now().Add(-retention).UnixMilli()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`DELETE FROM process_samples WHERE timestamp < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM process_command_lines WHERE id NOT IN (SELECT command_line_id FROM process_samples WHERE command_line_id IS NOT NULL)`); err != nil {
		return 0, err
	}
	ev, err := tx.Exec(`DELETE FROM process_events WHERE timestamp_ms < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	evN, err := ev.RowsAffected()
	if err != nil {
		return 0, err
	}
	inst, err := tx.Exec(`DELETE FROM process_instances WHERE last_observed_ms < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	instN, err := inst.RowsAffected()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM bazel_build_details WHERE build_id IN (SELECT build_id FROM builds WHERE start_time < ?)`, cutoff); err != nil {
		return 0, err
	}
	buildsRes, err := tx.Exec(`DELETE FROM builds WHERE start_time < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	buildsN, err := buildsRes.RowsAffected()
	if err != nil {
		return 0, err
	}
	sessionN, err := purgeSessions(tx, cutoff)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n + evN + instN + buildsN + sessionN, nil
}

// Open sessions survive retention. Closed sessions expire by completion time,
// so a long build that just finished keeps its summary for the full window.
func purgeSessions(tx *sql.Tx, cutoff int64) (int64, error) {
	statements := []string{
		`DELETE FROM build_session_process_links WHERE session_id IN (SELECT session_id FROM build_observation_sessions WHERE ended_at_ms < ?)`,
		`DELETE FROM build_observation_sessions WHERE ended_at_ms < ?`,
		`DELETE FROM observation_session_process_summaries WHERE session_name IN (SELECT name FROM observation_sessions WHERE closed_at_ms < ?)`,
		`DELETE FROM observation_session_processes WHERE session_name IN (SELECT name FROM observation_sessions WHERE closed_at_ms < ?)`,
		`DELETE FROM observation_sessions WHERE closed_at_ms < ?`,
	}
	var deleted int64
	for _, statement := range statements {
		result, err := tx.Exec(statement, cutoff)
		if err != nil {
			return 0, fmt.Errorf("purge observation sessions: %w", err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		deleted += n
	}
	return deleted, nil
}
