package analysis

import (
	"math"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

// Host correlation is deliberately live-only. These bounds are independent of
// the longer memory trend evidence window and do not authorize a history join.
const HostAlignmentWindowMs int64 = 10_000
const HostFreshnessWindowMs int64 = 60_000

// ContextMetric retains native units, source, acquisition time and availability.
// A value is usable only when both its own timestamp and its enclosing sample
// align. Missing/stale metrics serialize as null, never a substituted metric.
type ContextMetric struct {
	Value        any                    `json:"value"`
	Unit         string                 `json:"unit"`
	Availability telemetry.Availability `json:"availability"`
	SampledAtMs  int64                  `json:"sampled_at_ms"`
	Source       string                 `json:"source"`
	Alignment    string                 `json:"alignment"`
	Freshness    string                 `json:"freshness"`
}

type ProcessHostContext struct {
	Identity      telemetry.ProcessIdentity `json:"identity"`
	SampledAtMs   int64                     `json:"sampled_at_ms"`
	Alignment     string                    `json:"alignment"`
	Freshness     string                    `json:"freshness"`
	ResourceScope telemetry.ResourceScope   `json:"resource_scope"`
	Metrics       map[string]ContextMetric  `json:"metrics"`
}

// LiveHostContext describes overlap in one collector snapshot, not causality,
// exact host attribution, all machine processes, or build lifetime concurrency.
type LiveHostContext struct {
	SchemaVersion        int                      `json:"schema_version"`
	Mode                 string                   `json:"mode"`
	HostID               string                   `json:"host_id"`
	HostScope            telemetry.ResourceScope  `json:"host_scope"`
	HostResourceScope    telemetry.ResourceScope  `json:"host_resource_scope"`
	ProcessSampledAtMs   int64                    `json:"process_sampled_at_ms"`
	HostSampledAtMs      int64                    `json:"host_sampled_at_ms"`
	EvaluatedAtMs        int64                    `json:"evaluated_at_ms"`
	AlignmentWindowMs    int64                    `json:"alignment_window_ms"`
	FreshnessWindowMs    int64                    `json:"freshness_window_ms"`
	Alignment            string                   `json:"alignment"`
	Freshness            string                   `json:"freshness"`
	ObservedProcessCount int                      `json:"observed_process_count"`
	AlignedProcessCount  int                      `json:"aligned_process_count"`
	MissingProcessCount  int                      `json:"missing_process_count"`
	ObservedConcurrency  *int                     `json:"observed_concurrency"`
	ObservedRSSBytes     *int64                   `json:"observed_rss_bytes"`
	RSSContributorCount  int                      `json:"rss_contributor_count"`
	Host                 map[string]ContextMetric `json:"host"`
	Processes            []ProcessHostContext     `json:"processes"`
	Limitations          []string                 `json:"limitations"`
}

func freshness(at, now int64) string {
	if at <= 0 {
		return "missing"
	}
	if now <= 0 || at > now {
		return "invalid"
	}
	if now-at > HostFreshnessWindowMs {
		return "stale"
	}
	return "fresh"
}

func alignment(at, anchor int64) string {
	if at <= 0 || anchor <= 0 {
		return "missing"
	}
	if at > anchor && at-anchor > HostAlignmentWindowMs || anchor > at && anchor-at > HostAlignmentWindowMs {
		return "outside_window"
	}
	return "matched"
}

func contextMetric[T int64 | float64 | string](value *T, availability telemetry.Availability, at int64, source, unit string, anchor, now int64, enclosing bool) ContextMetric {
	if !availability.Valid() {
		availability = telemetry.NotCollected
	}
	m := ContextMetric{Unit: unit, Availability: availability, SampledAtMs: at, Source: source, Alignment: alignment(at, anchor), Freshness: freshness(at, now)}
	if availability != telemetry.Available {
		return m
	}
	if value == nil || at <= 0 {
		m.Availability = telemetry.NotCollected
		return m
	}
	switch v := any(*value).(type) {
	case int64:
		if v < 0 {
			m.Availability = telemetry.ProbeFailed
			return m
		}
	case float64:
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			m.Availability = telemetry.ProbeFailed
			return m
		}
	}
	if !enclosing || m.Alignment != "matched" || m.Freshness != "fresh" {
		m.Availability = telemetry.Stale
		return m
	}
	m.Value = *value
	return m
}

// CorrelateLiveHost uses ONLY the host embedded in the same live snapshot. The
// caller must supply its actual source host, never stamp projected history with
// the current host ID. In particular, the API must not pass View.Host here.
func CorrelateLiveHost(hostID string, snap model.Snapshot, now int64) LiveHostContext {
	c := LiveHostContext{SchemaVersion: 1, Mode: "live_only", HostID: hostID,
		HostScope: snap.Host.Scope, HostResourceScope: snap.Host.Resource.Scope,
		ProcessSampledAtMs: snap.SampledAtMs, HostSampledAtMs: snap.Host.SampledAtMs, EvaluatedAtMs: now,
		AlignmentWindowMs: HostAlignmentWindowMs, FreshnessWindowMs: HostFreshnessWindowMs,
		Alignment: alignment(snap.Host.SampledAtMs, snap.SampledAtMs), Freshness: freshness(snap.Host.SampledAtMs, now),
		ObservedProcessCount: len(snap.Processes), Processes: []ProcessHostContext{}, Host: map[string]ContextMetric{},
		Limitations: []string{"live_only", "observed_processes_only", "summed_rss_not_host_attribution", "io_counters_not_rates"}}
	if c.Freshness == "invalid" {
		c.Alignment = "outside_window"
	}
	usable := strings.TrimSpace(hostID) != "" && snap.Host.Scope == telemetry.ScopeHost && c.Alignment == "matched" && c.Freshness == "fresh" && freshness(snap.SampledAtMs, now) == "fresh"
	if strings.TrimSpace(hostID) == "" {
		c.Limitations = append(c.Limitations, "missing_host_identity")
	}
	if !usable {
		c.Limitations = append(c.Limitations, "host_context_unavailable")
	}
	h := snap.Host
	addInt := func(name string, m telemetry.IntMetric, unit string) {
		c.Host[name] = contextMetric(m.Value, m.Availability, m.SampledAtMs, m.Source, unit, snap.SampledAtMs, now, usable)
	}
	addReal := func(name string, m telemetry.RealMetric, unit string) {
		c.Host[name] = contextMetric(m.Value, m.Availability, m.SampledAtMs, m.Source, unit, snap.SampledAtMs, now, usable)
	}
	addString := func(name string, m telemetry.StringMetric) {
		c.Host[name] = contextMetric(m.Value, m.Availability, m.SampledAtMs, m.Source, "state", snap.SampledAtMs, now, usable)
	}
	addInt("logical_processors", h.LogicalProcessors, "count")
	addReal("cpu_usage_percent", h.CPUUsagePercent, "percent")
	addInt("memory_total_bytes", h.MemoryTotalBytes, "bytes")
	addInt("memory_available_bytes", h.MemoryAvailableBytes, "bytes")
	addInt("memory_used_bytes", h.MemoryUsedBytes, "bytes")
	addInt("swap_total_bytes", h.SwapTotalBytes, "bytes")
	addInt("swap_used_bytes", h.SwapUsedBytes, "bytes")
	addInt("commit_used_bytes", h.CommitUsedBytes, "bytes")
	addInt("commit_limit_bytes", h.CommitLimitBytes, "bytes")
	addString("memory_pressure_level", h.MemoryPressureLevel)
	addString("thermal_state", h.ThermalState)
	addReal("load1", h.Load1, "load")
	addReal("load5", h.Load5, "load")
	addReal("load15", h.Load15, "load")
	for _, psi := range []struct {
		name  string
		value telemetry.SomePSI
	}{{"psi_cpu", h.PSICPU}, {"psi_memory", h.PSIMemory}, {"psi_io", h.PSIIO}} {
		addReal(psi.name+".some_avg10", psi.value.SomeAvg10, "percent")
		addReal(psi.name+".some_avg60", psi.value.SomeAvg60, "percent")
		addReal(psi.name+".some_avg300", psi.value.SomeAvg300, "percent")
		addReal(psi.name+".full_avg10", psi.value.FullAvg10, "percent")
		addReal(psi.name+".full_avg60", psi.value.FullAvg60, "percent")
		addReal(psi.name+".full_avg300", psi.value.FullAvg300, "percent")
	}
	addResourceContext(c.Host, h.Resource, snap.SampledAtMs, now, usable)
	for name, m := range c.Host {
		c.Host[name] = withinContextWindow(m, h.SampledAtMs)
	}
	if len(snap.Processes) > MaxEvidenceSamples {
		c.MissingProcessCount = len(snap.Processes)
		c.Limitations = append(c.Limitations, "process_limit_exceeded", "missing_process_coverage")
		return c
	}
	if usable {
		zero := 0
		c.ObservedConcurrency = &zero
	}
	pidCounts := map[int32]int{}
	for _, p := range snap.Processes {
		pidCounts[p.PID]++
	}
	var rss int64
	for _, p := range snap.Processes {
		id := telemetry.ProcessIdentity{HostID: hostID, PID: p.PID, CreateTimeMs: p.StartTimeMs}
		row := ProcessHostContext{Identity: id, SampledAtMs: p.SampledAtMs, Alignment: alignment(p.SampledAtMs, snap.SampledAtMs), Freshness: freshness(p.SampledAtMs, now), ResourceScope: p.Resource.Scope, Metrics: map[string]ContextMetric{}}
		valid := usable && completeIdentity(id) && pidCounts[p.PID] == 1 && p.StartTimeMs <= p.SampledAtMs && row.Alignment == "matched" && alignment(p.SampledAtMs, h.SampledAtMs) == "matched" && row.Freshness == "fresh"
		if valid {
			c.AlignedProcessCount++
			(*c.ObservedConcurrency)++
		} else {
			c.MissingProcessCount++
		}
		// Alignment is geometric; coverage also requires fresh, complete identities.
		if !valid && row.Alignment == "matched" {
			row.Alignment = "unusable"
		}
		add := func(name string, v *int64, at int64, unit string) {
			a := telemetry.Available
			if v == nil {
				a = telemetry.NotCollected
			}
			row.Metrics[name] = contextMetric(v, a, at, "process_snapshot", unit, p.SampledAtMs, now, valid)
		}
		add("resident_bytes", p.ResidentBytes, p.SampledAtMs, "bytes")
		add("physical_footprint_bytes", p.PhysicalFootprintBytes, p.SampledAtMs, "bytes")
		add("private_committed_bytes", p.PrivateCommittedBytes, p.SampledAtMs, "bytes")
		add("swap_bytes", p.SwapBytes, p.SampledAtMs, "bytes")
		pssAt := int64(0)
		if p.ProportionalSampledAtMs != nil {
			pssAt = *p.ProportionalSampledAtMs
		}
		add("proportional_bytes", p.ProportionalBytes, pssAt, "bytes")
		add("logical_read_bytes_total", p.ReadBytes, p.SampledAtMs, "bytes")
		add("logical_write_bytes_total", p.WriteBytes, p.SampledAtMs, "bytes")
		add("disk_read_bytes_total", p.DiskReadBytes, p.SampledAtMs, "bytes")
		add("disk_write_bytes_total", p.DiskWriteBytes, p.SampledAtMs, "bytes")
		add("read_operations_total", p.ReadOperations, p.SampledAtMs, "count")
		add("write_operations_total", p.WriteOperations, p.SampledAtMs, "count")
		cpuAvailability := telemetry.Available
		if p.CPUCoresUsed == nil {
			cpuAvailability = telemetry.NotCollected
		}
		row.Metrics["cpu_cores_used"] = contextMetric(p.CPUCoresUsed, cpuAvailability, p.SampledAtMs, "process_snapshot", "cores", p.SampledAtMs, now, valid)
		addResourceContext(row.Metrics, p.Resource, p.SampledAtMs, now, valid)
		for name, m := range row.Metrics {
			m = withinContextWindow(m, snap.SampledAtMs, h.SampledAtMs)
			if m.Value != nil && m.SampledAtMs < p.StartTimeMs {
				m.Value, m.Availability, m.Alignment = nil, telemetry.Stale, "invalid_incarnation"
			}
			row.Metrics[name] = m
		}
		if value, ok := row.Metrics["resident_bytes"].Value.(int64); ok {
			if rss >= 0 && value > math.MaxInt64-rss {
				c.Limitations = append(c.Limitations, "rss_sum_overflow")
				rss = -1
			} else if rss >= 0 {
				rss += value
			}
			c.RSSContributorCount++
		}
		c.Processes = append(c.Processes, row)
	}
	if c.RSSContributorCount > 0 && rss >= 0 {
		c.ObservedRSSBytes = &rss
	}
	if c.MissingProcessCount > 0 {
		c.Limitations = append(c.Limitations, "missing_process_coverage")
	}
	if c.RSSContributorCount < c.AlignedProcessCount {
		c.Limitations = append(c.Limitations, "missing_rss_coverage")
	}
	return c
}

func withinContextWindow(m ContextMetric, anchors ...int64) ContextMetric {
	for _, anchor := range anchors {
		if m.Value != nil && alignment(m.SampledAtMs, anchor) != "matched" {
			m.Value, m.Availability, m.Alignment = nil, telemetry.Stale, "outside_window"
		}
	}
	return m
}

func addResourceContext(out map[string]ContextMetric, r telemetry.ResourceMetrics, anchor, now int64, usable bool) {
	addInt := func(name string, m telemetry.IntMetric, unit string) {
		out["resource."+name] = contextMetric(m.Value, m.Availability, m.SampledAtMs, m.Source, unit, anchor, now, usable)
	}
	addReal := func(name string, m telemetry.RealMetric, unit string) {
		out["resource."+name] = contextMetric(m.Value, m.Availability, m.SampledAtMs, m.Source, unit, anchor, now, usable)
	}
	addReal("cpu_quota_cores", r.CPUQuotaCores, "cores")
	addReal("cpu_usage_seconds_total", r.CPUUsageSecondsTotal, "seconds")
	addReal("cpu_throttled_seconds_total", r.CPUThrottledSecondsTotal, "seconds")
	addInt("memory_current_bytes", r.MemoryCurrentBytes, "bytes")
	addInt("memory_limit_bytes", r.MemoryLimitBytes, "bytes")
	addInt("memory_oom_total", r.MemoryOOMTotal, "count")
	addInt("memory_oom_kill_total", r.MemoryOOMKillTotal, "count")
	addInt("commit_used_bytes", r.CommitUsedBytes, "bytes")
	addInt("commit_limit_bytes", r.CommitLimitBytes, "bytes")
	addReal("job_cpu_time_seconds_total", r.JobCPUTimeSecondsTotal, "seconds")
	addInt("job_memory_usage_bytes", r.JobMemoryUsageBytes, "bytes")
	addInt("job_process_count", r.JobProcessCount, "count")
}
