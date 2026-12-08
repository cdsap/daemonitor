package store

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

// ErrLifecycleOverflow means the window contains more lanes than the requested limit.
var ErrLifecycleOverflow = fmt.Errorf("lifecycle query exceeds limit")

// LifecycleFilter selects incarnation lanes. Zero PID and CreateTimeMs leave those dimensions open.
type LifecycleFilter struct {
	HostID       string
	SinceMs      int64
	UntilMs      int64
	Limit        int
	PID          int32
	CreateTimeMs int64
	ProcessType  string
	Ecosystem    string
	SessionID    string
}

// LifecycleLanes returns incarnation lanes that overlap the window.
// Lanes are keyed by host, PID and OS create time. A process that was never
// observed is omitted rather than invented.
func (s *Store) LifecycleLanes(filter LifecycleFilter) ([]model.LifecycleLane, error) {
	if filter.HostID == "" {
		return nil, fmt.Errorf("host_id is required")
	}
	if filter.SinceMs < 0 || filter.UntilMs <= filter.SinceMs {
		return nil, fmt.Errorf("lifecycle window must be positive")
	}
	if filter.UntilMs-filter.SinceMs > model.MaxLifecycleWindowMs {
		return nil, fmt.Errorf("lifecycle window exceeds %d ms", model.MaxLifecycleWindowMs)
	}
	if filter.Limit <= 0 || filter.Limit > model.MaxLifecycleLanes {
		return nil, fmt.Errorf("limit must be 1..%d", model.MaxLifecycleLanes)
	}

	conds := []string{
		"host_id = ?",
		"first_observed_ms <= ?",
		"last_observed_ms >= ?",
	}
	args := []any{filter.HostID, filter.UntilMs, filter.SinceMs}
	if filter.PID > 0 {
		conds = append(conds, "pid = ?")
		args = append(args, filter.PID)
	}
	if filter.CreateTimeMs > 0 {
		conds = append(conds, "create_time_ms = ?")
		args = append(args, filter.CreateTimeMs)
	}
	if processType := strings.TrimSpace(filter.ProcessType); processType != "" {
		conds = append(conds, "process_type = ?")
		args = append(args, processType)
	}
	if eco := strings.TrimSpace(filter.Ecosystem); eco != "" {
		conds = append(conds, `EXISTS (
SELECT 1 FROM process_samples ps
WHERE ps.host_id = process_instances.host_id AND ps.pid = process_instances.pid
  AND ps.start_time_ms = process_instances.create_time_ms
  AND ps.build_system = ?)`)
		args = append(args, string(model.NormalizeBuildSystem(eco)))
	}
	if session := strings.TrimSpace(filter.SessionID); session != "" {
		conds = append(conds, `(
EXISTS (
  SELECT 1 FROM build_session_process_links l
  JOIN build_observation_sessions b ON b.session_id = l.session_id
  WHERE l.session_id = ? AND b.host_id = process_instances.host_id
    AND l.pid = process_instances.pid AND l.start_time_ms = process_instances.create_time_ms
) OR EXISTS (
  SELECT 1 FROM observation_session_process_summaries o
  WHERE o.session_name = ? AND o.host_id = process_instances.host_id
    AND o.pid = process_instances.pid AND o.start_time_ms = process_instances.create_time_ms
))`)
		args = append(args, session, session)
	}
	args = append(args, filter.Limit+1)
	rows, err := s.db.Query(`
SELECT id, host_id, pid, create_time_ms, process_type, first_observed_ms, last_observed_ms, disappeared_at_ms
FROM process_instances
WHERE `+strings.Join(conds, " AND ")+`
ORDER BY first_observed_ms, pid, create_time_ms
LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lanes := make([]model.LifecycleLane, 0)
	for rows.Next() {
		var lane model.LifecycleLane
		var disappeared sql.NullInt64
		if err := rows.Scan(
			&lane.ProcessInstanceID, &lane.HostID, &lane.PID, &lane.CreateTimeMs, &lane.ProcessType,
			&lane.FirstObservedMs, &lane.LastObservedMs, &disappeared,
		); err != nil {
			return nil, err
		}
		lane.SchemaVersion = model.LifecycleSchemaVersion
		lane.State = "active"
		lane.Sessions = []string{}
		lane.Gaps = []model.LifecycleGap{}
		lane.Limitations = []string{}
		if disappeared.Valid {
			at := disappeared.Int64
			lane.DisappearanceDetectedAtMs = &at
			lane.State = "disappeared"
			lane.Limitations = append(lane.Limitations, "disappearance_is_not_exit_time")
		}
		lanes = append(lanes, lane)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(lanes) > filter.Limit {
		return nil, ErrLifecycleOverflow
	}
	for i := range lanes {
		if err := s.fillLifecycleLane(&lanes[i], filter); err != nil {
			return nil, err
		}
	}
	return lanes, nil
}

func (s *Store) fillLifecycleLane(lane *model.LifecycleLane, filter LifecycleFilter) error {
	eco, err := s.laneEcosystem(lane.HostID, lane.PID, lane.CreateTimeMs, filter.SinceMs, filter.UntilMs)
	if err != nil {
		return err
	}
	lane.Ecosystem = eco
	assoc, sessions, err := s.laneAssociation(lane.HostID, lane.PID, lane.CreateTimeMs, filter.SessionID)
	if err != nil {
		return err
	}
	lane.Association = assoc
	lane.Sessions = sessions
	gaps, err := s.laneGaps(lane, filter.SinceMs, filter.UntilMs)
	if err != nil {
		return err
	}
	lane.Gaps = gaps
	if len(gaps) > 0 {
		lane.Limitations = append(lane.Limitations, "missing_intervals_unknown")
	}
	return nil
}

func (s *Store) laneEcosystem(hostID string, pid int32, createTimeMs, since, until int64) (string, error) {
	var eco sql.NullString
	err := s.db.QueryRow(`
SELECT build_system FROM process_samples
WHERE host_id=? AND pid=? AND start_time_ms=? AND timestamp>=? AND timestamp<=?
  AND build_system IS NOT NULL AND build_system != ''
ORDER BY timestamp DESC LIMIT 1`, hostID, pid, createTimeMs, since, until).Scan(&eco)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return eco.String, nil
}

func (s *Store) laneAssociation(hostID string, pid int32, createTimeMs int64, sessionID string) (string, []string, error) {
	type link struct {
		session     string
		association string
	}
	var links []link
	sessionSQL := ""
	args := []any{hostID, pid, createTimeMs}
	if sessionID != "" {
		sessionSQL = " AND l.session_id = ?"
		args = append(args, sessionID)
	}
	rows, err := s.db.Query(`
SELECT l.session_id, l.association
FROM build_session_process_links l
JOIN build_observation_sessions b ON b.session_id = l.session_id
WHERE b.host_id=? AND l.pid=? AND l.start_time_ms=?`+sessionSQL, args...)
	if err != nil {
		return "", nil, err
	}
	for rows.Next() {
		var item link
		if err := rows.Scan(&item.session, &item.association); err != nil {
			rows.Close()
			return "", nil, err
		}
		links = append(links, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", nil, err
	}
	rows.Close()

	obsSQL := ""
	obsArgs := []any{hostID, pid, createTimeMs}
	if sessionID != "" {
		obsSQL = " AND session_name = ?"
		obsArgs = append(obsArgs, sessionID)
	}
	obs, err := s.db.Query(`
SELECT session_name, association FROM observation_session_process_summaries
WHERE host_id=? AND pid=? AND start_time_ms=?`+obsSQL, obsArgs...)
	if err != nil {
		return "", nil, err
	}
	for obs.Next() {
		var item link
		if err := obs.Scan(&item.session, &item.association); err != nil {
			obs.Close()
			return "", nil, err
		}
		links = append(links, item)
	}
	if err := obs.Err(); err != nil {
		obs.Close()
		return "", nil, err
	}
	obs.Close()

	if len(links) == 0 {
		return "unassociated", []string{}, nil
	}
	names := make([]string, 0, len(links))
	assocs := map[string]struct{}{}
	for _, item := range links {
		names = append(names, item.session)
		assocs[item.association] = struct{}{}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	if len(names) > 1 || len(assocs) != 1 {
		return "ambiguous", names, nil
	}
	for assoc := range assocs {
		if assoc == "" || assoc == "ambiguous" {
			return "ambiguous", names, nil
		}
		return assoc, names, nil
	}
	return "unassociated", names, nil
}

func (s *Store) laneGaps(lane *model.LifecycleLane, since, until int64) ([]model.LifecycleGap, error) {
	rows, err := s.db.Query(`
SELECT timestamp FROM process_samples
WHERE host_id=? AND pid=? AND start_time_ms=? AND timestamp>=? AND timestamp<=?
ORDER BY timestamp`, lane.HostID, lane.PID, lane.CreateTimeMs, since, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	from := lane.FirstObservedMs
	if from < since {
		from = since
	}
	to := lane.LastObservedMs
	if to > until {
		to = until
	}
	// Keep only the previous timestamp. A long history must not be copied into memory.
	var prev int64
	seen := false
	var gaps []model.LifecycleGap
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, err
		}
		if seen && ts-prev > model.LifecycleGapThresholdMs {
			gaps = append(gaps, model.LifecycleGap{FromMs: prev, UntilMs: ts, State: "unknown"})
		}
		prev = ts
		seen = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !seen {
		return lifecycleGaps(nil, from, to), nil
	}
	if gaps == nil {
		return []model.LifecycleGap{}, nil
	}
	return gaps, nil
}

func lifecycleGaps(samples []int64, from, until int64) []model.LifecycleGap {
	gaps := []model.LifecycleGap{}
	if len(samples) == 0 {
		if until > from {
			gaps = append(gaps, model.LifecycleGap{FromMs: from, UntilMs: until, State: "unknown"})
		}
		return gaps
	}
	prev := samples[0]
	for _, ts := range samples[1:] {
		if ts-prev > model.LifecycleGapThresholdMs {
			gaps = append(gaps, model.LifecycleGap{FromMs: prev, UntilMs: ts, State: "unknown"})
		}
		prev = ts
	}
	return gaps
}
