package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

var ErrTimelineLimit = errors.New("timeline_limit_exceeded: narrow the window or filters, or increase limit")

// Timeline reads one consistent, bounded projection of persisted evidence. The budget
// counts lanes, events and relationships together; no partial response implies coverage.
func (s *Store) Timeline(ctx context.Context, q model.TimelineQuery) (model.Timeline, error) {
	out := model.Timeline{SchemaVersion: 1, Query: q, Lanes: []model.ProcessLane{}, Limitations: []string{
		"intervals_between_observations_unknown", "disappearance_is_detection_not_exit", "unobserved_processes_not_reconstructed", "state_is_latest_persisted_observation", "session_links_may_be_unavailable_until_finalization",
	}}
	if err := q.Validate(); err != nil {
		return out, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	query := `SELECT id,host_id,pid,create_time_ms,process_type,first_observed_ms,last_observed_ms,disappeared_at_ms
 FROM process_instances pi WHERE host_id=? AND pid>0 AND create_time_ms>0 AND first_observed_ms<=?
 AND (last_observed_ms>=? OR disappeared_at_ms>=? OR disappeared_at_ms IS NULL)`
	args := []any{q.HostID, q.UntilMs, q.SinceMs, q.SinceMs}
	if q.InstanceID != "" {
		query += ` AND id=?`
		args = append(args, q.InstanceID)
	}
	if q.Role != "" {
		query += ` AND process_type=?`
		args = append(args, q.Role)
	}
	if q.Ecosystem != "" {
		bs, _ := model.ParseBuildSystemFilter(q.Ecosystem)
		// Classification uses only persisted roles, never private command lines.
		known := []string{"GRADLE_DAEMON", "GRADLE_WRAPPER", "TEST_WORKER", "GRADLE_WORKER", "UNKNOWN_GRADLE_WORKER", "JAVA_GRADLE_RELATED", "BAZEL_SERVER", "BAZEL_TEST", "BAZEL_WORKER", "XCODE_BUILD", "XCODE_BUILD_SERVICE", "XCODE_COMPILER", "XCODE_TOOL", "KOTLIN_TOOLCHAIN"}
		roles := []string{}
		for _, r := range known {
			if bs == model.BuildSystemUnknown || model.FallbackBuildSystem(r) == bs {
				roles = append(roles, r)
			}
		}
		predicate := " IN ("
		if bs == model.BuildSystemUnknown {
			predicate = " NOT IN ("
		}
		query += ` AND process_type` + predicate + strings.TrimSuffix(strings.Repeat("?,", len(roles)), ",") + ")"
		for _, r := range roles {
			args = append(args, r)
		}
	}
	if q.SessionID != "" {
		query += ` AND EXISTS (SELECT 1 FROM build_session_process_links l JOIN build_observation_sessions b ON b.session_id=l.session_id
  WHERE l.pid=pi.pid AND l.start_time_ms=pi.create_time_ms AND b.host_id=pi.host_id AND b.session_id=?
  AND b.started_at_ms<=? AND (b.ended_at_ms IS NULL OR b.ended_at_ms>=?))`
		args = append(args, q.SessionID, q.UntilMs, q.SinceMs)
	}
	query += ` ORDER BY first_observed_ms,id LIMIT ?`
	args = append(args, q.Limit+1)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var l model.ProcessLane
		if err := rows.Scan(&l.InstanceID, &l.HostID, &l.PID, &l.CreateTimeMs, &l.Role, &l.FirstObservedMs, &l.LastObservedMs, &l.DisappearanceDetectedMs); err != nil {
			rows.Close()
			return out, err
		}
		l.State = "active"
		if l.DisappearanceDetectedMs != nil {
			l.State = "disappeared"
		}
		l.Ecosystem = model.FallbackBuildSystem(l.Role)
		l.Relationships = []model.TimelineRelationship{}
		l.Events = []model.ProcessEvent{}
		out.Lanes = append(out.Lanes, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	budget := q.Limit - len(out.Lanes)
	if budget < 0 {
		return out, ErrTimelineLimit
	}
	for i := range out.Lanes {
		l := &out.Lanes[i]
		links, err := tx.QueryContext(ctx, `SELECT b.session_id,b.ecosystem,l.association FROM build_session_process_links l
   JOIN build_observation_sessions b ON b.session_id=l.session_id
   WHERE b.host_id=? AND l.pid=? AND l.start_time_ms=? AND b.started_at_ms<=? AND (b.ended_at_ms IS NULL OR b.ended_at_ms>=?)
   ORDER BY b.session_id LIMIT ?`, l.HostID, l.PID, l.CreateTimeMs, q.UntilMs, q.SinceMs, budget+1)
		if err != nil {
			return out, err
		}
		for links.Next() {
			var r model.TimelineRelationship
			if err := links.Scan(&r.SessionID, &r.Ecosystem, &r.Association); err != nil {
				links.Close()
				return out, err
			}
			l.Relationships = append(l.Relationships, r)
			budget--
		}
		err = links.Err()
		links.Close()
		if err != nil {
			return out, err
		}
		if budget < 0 {
			return out, ErrTimelineLimit
		}
		events, err := tx.QueryContext(ctx, `SELECT schema_version,event_type,timestamp_ms,process_instance_id,pid,COALESCE(process_type,''),source
   FROM process_events WHERE process_instance_id=? AND timestamp_ms>=? AND timestamp_ms<=? ORDER BY timestamp_ms,id LIMIT ?`, l.InstanceID, q.SinceMs, q.UntilMs, budget+1)
		if err != nil {
			return out, err
		}
		for events.Next() {
			var e model.ProcessEvent
			if err := events.Scan(&e.SchemaVersion, &e.EventType, &e.TimestampMs, &e.ProcessInstanceID, &e.PID, &e.ProcessType, &e.Source); err != nil {
				events.Close()
				return out, err
			}
			l.Events = append(l.Events, e)
			budget--
		}
		err = events.Err()
		events.Close()
		if err != nil {
			return out, err
		}
		if budget < 0 {
			return out, ErrTimelineLimit
		}
	}
	return out, tx.Commit()
}
