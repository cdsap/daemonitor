package analysis

import (
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

const HostCorrelationSchemaVersion = 1

// HostCorrelationQuery asks whether one incarnation overlaps the live host sample.
type HostCorrelationQuery struct {
	HostID       string
	PID          int32
	CreateTimeMs int64
	SinceMs      int64
	UntilMs      int64
}

// HostCorrelation is the live-only alignment of one process window with the current host sample.
// Host is omitted whenever the live reading would be standing in for history.
type HostCorrelation struct {
	SchemaVersion int                    `json:"schema_version"`
	HostID        string                 `json:"host_id"`
	PID           int32                  `json:"pid"`
	CreateTimeMs  int64                  `json:"create_time_ms"`
	SinceMs       int64                  `json:"since_ms"`
	UntilMs       int64                  `json:"until_ms"`
	Alignment     string                 `json:"alignment"`
	FreshnessMs   *int64                 `json:"freshness_ms"`
	Coverage      string                 `json:"coverage"`
	Limitations   []string               `json:"limitations"`
	Host          *telemetry.HostMetrics `json:"host,omitempty"`
}

// CorrelateHost applies the live-only rule. now is the caller's clock.
// coreHostID is the host this core is sampling. live processes are the current snapshot.
func CorrelateHost(query HostCorrelationQuery, live telemetry.HostMetrics, processes []model.Process, coreHostID string, now time.Time) HostCorrelation {
	out := HostCorrelation{
		SchemaVersion: HostCorrelationSchemaVersion,
		HostID:        query.HostID,
		PID:           query.PID,
		CreateTimeMs:  query.CreateTimeMs,
		SinceMs:       query.SinceMs,
		UntilMs:       query.UntilMs,
		Coverage:      "none",
		Limitations:   []string{"summed_process_rss_is_not_host_memory"},
	}
	if query.HostID == "" || query.HostID != coreHostID {
		out.Alignment = "missing"
		out.Limitations = append(out.Limitations, "host_mismatch")
		return out
	}
	if live.SampledAtMs <= 0 {
		out.Alignment = "missing"
		out.Limitations = append(out.Limitations, "host_sample_unavailable")
		return out
	}
	fresh := now.UnixMilli() - live.SampledAtMs
	if fresh < 0 {
		fresh = 0
	}
	out.FreshnessMs = &fresh
	if query.SinceMs > live.SampledAtMs || query.UntilMs < live.SampledAtMs {
		out.Alignment = "unavailable"
		out.Limitations = append(out.Limitations, "host_history_not_retained")
		return out
	}
	if fresh > maximumEvidenceGapMs {
		out.Alignment = "stale"
		out.Limitations = append(out.Limitations, "host_sample_stale")
		return out
	}
	if !processLive(processes, query.PID, query.CreateTimeMs) {
		out.Alignment = "missing"
		out.Limitations = append(out.Limitations, "process_not_in_live_snapshot")
		return out
	}
	out.Host = &live
	window := query.UntilMs - query.SinceMs
	if window > maximumEvidenceGapMs {
		out.Alignment = "partial"
		out.Coverage = "live_point"
		out.Limitations = append(out.Limitations, "host_history_not_retained", "window_not_fully_aligned")
		return out
	}
	out.Alignment = "aligned"
	out.Coverage = "live"
	return out
}

func processLive(processes []model.Process, pid int32, createTimeMs int64) bool {
	for _, p := range processes {
		if p.PID == pid && p.StartTimeMs == createTimeMs && createTimeMs > 0 {
			return true
		}
	}
	return false
}
