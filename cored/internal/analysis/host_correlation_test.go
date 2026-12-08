package analysis

import (
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestCorrelateHostReportsAlignmentWithoutRewritingHistory(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	live := telemetry.HostMetrics{
		SampledAtMs:         now.UnixMilli() - 1_000,
		Scope:               telemetry.ScopeLinuxCgroup,
		MemoryPressureLevel: telemetry.StringAvailable("critical", now.UnixMilli()-1_000, "sysctl"),
		ThermalState:        telemetry.StringAvailable("nominal", now.UnixMilli()-1_000, "notify"),
		Resource: telemetry.ResourceMetrics{
			Scope:            telemetry.ScopeLinuxCgroup,
			MemoryLimitBytes: telemetry.IntAvailable(512, now.UnixMilli()-1_000, "cgroup"),
		},
	}
	processes := []model.Process{{PID: 7, StartTimeMs: 50, RSSMemoryMB: 900}}
	query := HostCorrelationQuery{HostID: "host-a", PID: 7, CreateTimeMs: 50, SinceMs: now.UnixMilli() - 30_000, UntilMs: now.UnixMilli()}

	aligned := CorrelateHost(query, live, processes, "host-a", now)
	if aligned.Alignment != "aligned" || aligned.Coverage != "live" || aligned.Host == nil {
		t.Fatalf("aligned=%+v", aligned)
	}
	if aligned.Host.Resource.Scope != telemetry.ScopeLinuxCgroup || aligned.Host.Resource.MemoryLimitBytes.Value == nil || *aligned.Host.Resource.MemoryLimitBytes.Value != 512 {
		t.Fatalf("cgroup limit was rewritten: %+v", aligned.Host.Resource)
	}
	if aligned.Host.MemoryPressureLevel.Value == nil || *aligned.Host.MemoryPressureLevel.Value != "critical" {
		t.Fatalf("pressure=%+v", aligned.Host.MemoryPressureLevel)
	}
	if aligned.Host.ThermalState.Value == nil || aligned.Host.ThermalState.Availability != telemetry.Available {
		t.Fatalf("thermal=%+v", aligned.Host.ThermalState)
	}
	unsupportedHost := live
	unsupportedHost.ThermalState = telemetry.StringUnavailable(telemetry.Unsupported, "thermal")
	unsupported := CorrelateHost(query, unsupportedHost, processes, "host-a", now)
	if unsupported.Alignment != "aligned" || unsupported.Host == nil || unsupported.Host.ThermalState.Availability != telemetry.Unsupported || unsupported.Host.ThermalState.Value != nil {
		t.Fatalf("unsupported thermal became a value: %+v", unsupported.Host)
	}
	for _, limit := range aligned.Limitations {
		if limit == "summed_process_rss_is_not_host_memory" {
			goto historical
		}
	}
	t.Fatal("rss attribution limitation missing")

historical:
	old := query
	old.SinceMs = 10_000
	old.UntilMs = 20_000
	historical := CorrelateHost(old, live, processes, "host-a", now)
	if historical.Alignment != "unavailable" || historical.Host != nil || !hasLimitation(historical, "host_history_not_retained") {
		t.Fatalf("historical=%+v", historical)
	}

	staleHost := live
	staleHost.SampledAtMs = now.UnixMilli() - maximumEvidenceGapMs - 1
	staleQuery := query
	staleQuery.SinceMs = staleHost.SampledAtMs - 1_000
	staleQuery.UntilMs = staleHost.SampledAtMs + 1_000
	stale := CorrelateHost(staleQuery, staleHost, processes, "host-a", now)
	if stale.Alignment != "stale" || stale.Host != nil || stale.FreshnessMs == nil {
		t.Fatalf("stale=%+v", stale)
	}

	missing := CorrelateHost(query, telemetry.HostMetrics{}, processes, "host-a", now)
	if missing.Alignment != "missing" || missing.Host != nil || !hasLimitation(missing, "host_sample_unavailable") {
		t.Fatalf("missing=%+v", missing)
	}

	other := CorrelateHost(query, live, processes, "host-b", now)
	if other.Alignment != "missing" || other.Host != nil || !hasLimitation(other, "host_mismatch") {
		t.Fatalf("other host=%+v", other)
	}

	absent := CorrelateHost(query, live, nil, "host-a", now)
	if absent.Alignment != "missing" || absent.Host != nil || !hasLimitation(absent, "process_not_in_live_snapshot") {
		t.Fatalf("absent=%+v", absent)
	}

	wide := query
	wide.SinceMs = now.UnixMilli() - maximumEvidenceGapMs - 1
	partial := CorrelateHost(wide, live, processes, "host-a", now)
	if partial.Alignment != "partial" || partial.Coverage != "live_point" || partial.Host == nil {
		t.Fatalf("partial=%+v", partial)
	}
	if partial.Host.MemoryUsedBytes.Value != nil && *partial.Host.MemoryUsedBytes.Value == processes[0].RSSMemoryMB {
		t.Fatal("process RSS was copied onto the host")
	}
}

func hasLimitation(result HostCorrelation, want string) bool {
	for _, item := range result.Limitations {
		if item == want {
			return true
		}
	}
	return false
}
