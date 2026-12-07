package analysis

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func hostContextFixture() model.Snapshot {
	return model.Snapshot{SampledAtMs: 100_000,
		Host: telemetry.HostMetrics{SampledAtMs: 99_000, Scope: telemetry.ScopeHost,
			LogicalProcessors:   telemetry.IntAvailable(8, 99_000, "os"),
			CPUUsagePercent:     telemetry.RealAvailable(40, 99_000, "os"),
			MemoryPressureLevel: telemetry.StringAvailable("critical", 99_000, "sysctl"),
			ThermalState:        telemetry.StringAvailable("heavy", 99_000, "notify"),
		},
		Processes: []model.Process{{PID: 42, StartTimeMs: 1, SampledAtMs: 100_000,
			ResidentBytes: contextPtr(100), ProportionalBytes: contextPtr(70), ProportionalSampledAtMs: contextPtr(98_000),
			PhysicalFootprintBytes: contextPtr(90), PrivateCommittedBytes: contextPtr(120), DiskReadBytes: contextPtr(200),
			Resource: telemetry.ResourceMetrics{Scope: telemetry.ScopeLinuxCgroup,
				CPUQuotaCores:    telemetry.RealAvailable(1.5, 99_000, "cgroup_v2"),
				MemoryLimitBytes: telemetry.IntAvailable(512, 99_000, "cgroup_v2"),
			},
		}},
	}
}

func contextPtr(v int64) *int64 { return &v }

func TestHostContextAlignmentCoverageAndSemantics(t *testing.T) {
	snap := hostContextFixture()
	c := CorrelateLiveHost("host-a", snap, 101_000)
	if c.Alignment != "matched" || c.Freshness != "fresh" || c.AlignedProcessCount != 1 || c.ObservedConcurrency == nil || *c.ObservedConcurrency != 1 || *c.ObservedRSSBytes != 100 {
		t.Fatalf("context=%+v", c)
	}
	for name, want := range map[string]int64{"resident_bytes": 100, "proportional_bytes": 70, "physical_footprint_bytes": 90, "private_committed_bytes": 120, "disk_read_bytes_total": 200} {
		if got := c.Processes[0].Metrics[name].Value; got != want {
			t.Fatalf("%s=%v", name, got)
		}
	}
	if c.Processes[0].Identity.HostID != "host-a" || c.Processes[0].ResourceScope != telemetry.ScopeLinuxCgroup || c.Processes[0].Metrics["resource.cpu_quota_cores"].Value != 1.5 || c.Host["thermal_state"].Value != "heavy" {
		t.Fatalf("platform semantics lost: %+v", c)
	}
	for _, limitation := range []string{"live_only", "observed_processes_only", "summed_rss_not_host_attribution"} {
		if !slices.Contains(c.Limitations, limitation) {
			t.Fatal(c.Limitations)
		}
	}
}

func TestHostContextMissingStaleAndHistoricalWindows(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		mutate               func(*model.Snapshot)
		now                  int64
		alignment, freshness string
	}{
		{"missing", func(s *model.Snapshot) { s.Host = telemetry.HostMetrics{} }, 101_000, "missing", "missing"},
		{"old host", func(s *model.Snapshot) { s.Host.SampledAtMs = 1 }, 101_000, "outside_window", "stale"},
		{"current host with old process", func(s *model.Snapshot) { s.Host.SampledAtMs = 200_000 }, 200_000, "outside_window", "fresh"},
		{"stale snapshot", func(s *model.Snapshot) {}, 200_000, "matched", "stale"},
		{"future host", func(s *model.Snapshot) { s.Host.SampledAtMs = 102_000 }, 101_000, "outside_window", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := hostContextFixture()
			tc.mutate(&snap)
			c := CorrelateLiveHost("host-a", snap, tc.now)
			if c.Alignment != tc.alignment || c.Freshness != tc.freshness || c.ObservedConcurrency != nil || c.ObservedRSSBytes != nil || c.AlignedProcessCount != 0 || c.MissingProcessCount != 1 || c.Host["cpu_usage_percent"].Value != nil {
				t.Fatalf("%+v", c)
			}
		})
	}
}

func TestHostContextPartialCoverageAndMetricFreshness(t *testing.T) {
	snap := hostContextFixture()
	snap.Processes = append(snap.Processes, model.Process{PID: 43, StartTimeMs: 2, SampledAtMs: 20_000})
	snap.Processes[0].ProportionalSampledAtMs = contextPtr(1)
	snap.Host.ThermalState = telemetry.StringMetric{Availability: telemetry.Unsupported, Value: new(string)}
	c := CorrelateLiveHost("host-a", snap, 101_000)
	if c.AlignedProcessCount != 1 || c.MissingProcessCount != 1 || *c.ObservedConcurrency != 1 || c.Processes[0].Metrics["proportional_bytes"].Value != nil || c.Host["thermal_state"].Availability != telemetry.Unsupported || c.Host["thermal_state"].Value != nil {
		t.Fatalf("%+v", c)
	}
	if !slices.Contains(c.Limitations, "missing_process_coverage") {
		t.Fatal(c.Limitations)
	}
	if *snap.Processes[0].ProportionalBytes != 70 {
		t.Fatal("input mutated")
	}
	// Missing resident bytes do not become legacy RSS or another memory family.
	snap.Processes[0].ResidentBytes = nil
	c = CorrelateLiveHost("host-a", snap, 101_000)
	if c.ObservedRSSBytes != nil || c.RSSContributorCount != 0 {
		t.Fatal(c)
	}
}

func TestHostContextIdentityAndBounds(t *testing.T) {
	for _, tc := range []struct {
		host    string
		pid     int32
		created int64
	}{{"", 42, 1}, {"host-a", 0, 1}, {"host-a", 42, 0}, {"host-a", 42, 100_001}} {
		snap := hostContextFixture()
		snap.Processes[0].PID, snap.Processes[0].StartTimeMs = tc.pid, tc.created
		c := CorrelateLiveHost(tc.host, snap, 101_000)
		if c.AlignedProcessCount != 0 || c.MissingProcessCount != 1 {
			t.Fatal(c)
		}
	}
	snap := hostContextFixture()
	snap.Processes = append(snap.Processes, snap.Processes[0])
	c := CorrelateLiveHost("host-a", snap, 101_000)
	if c.AlignedProcessCount != 0 || c.MissingProcessCount != 2 {
		t.Fatal("duplicate incarnation counted", c)
	}
	snap.Processes[1].StartTimeMs = 2
	c = CorrelateLiveHost("host-a", snap, 101_000)
	if c.AlignedProcessCount != 0 || c.MissingProcessCount != 2 {
		t.Fatal("conflicting incarnations counted", c)
	}
	snap.Processes = make([]model.Process, MaxEvidenceSamples+1)
	c = CorrelateLiveHost("host-a", snap, 101_000)
	if len(c.Processes) != 0 || !slices.Contains(c.Limitations, "process_limit_exceeded") {
		t.Fatal(c)
	}
}

func TestHostContextMetricAcquisitionBounds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*model.Snapshot)
	}{
		{"old PSS incarnation", func(s *model.Snapshot) { s.Processes[0].StartTimeMs = 99_000 }},
		{"PSS outside host window", func(s *model.Snapshot) {
			s.Host.SampledAtMs = 110_000
			s.Processes[0].ProportionalSampledAtMs = contextPtr(90_000)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := hostContextFixture()
			tc.mutate(&snap)
			c := CorrelateLiveHost("host-a", snap, 110_000)
			if c.Processes[0].Metrics["proportional_bytes"].Value != nil {
				t.Fatal("unaligned PSS accepted", c.Processes[0])
			}
		})
	}
	snap := hostContextFixture()
	snap.Host.CPUUsagePercent = telemetry.RealAvailable(math.NaN(), 99_000, "os")
	c := CorrelateLiveHost("host-a", snap, 101_000)
	if c.Host["cpu_usage_percent"].Value != nil || c.Host["cpu_usage_percent"].Availability != telemetry.ProbeFailed {
		t.Fatal(c.Host)
	}
	if _, err := json.Marshal(c); err != nil {
		t.Fatal(err)
	}
}

func TestHostContextEmptyBoundaryAndRSSOverflow(t *testing.T) {
	snap := hostContextFixture()
	snap.Processes = nil
	c := CorrelateLiveHost("host-a", snap, 159_000)
	if c.ObservedConcurrency == nil || *c.ObservedConcurrency != 0 || c.Freshness != "fresh" {
		t.Fatal(c)
	}
	c = CorrelateLiveHost("host-a", snap, 160_001)
	if c.ObservedConcurrency != nil || c.Freshness != "stale" {
		t.Fatal(c)
	}
	snap = hostContextFixture()
	snap.Processes[0].ResidentBytes = contextPtr(math.MaxInt64)
	for i := 1; i < 3; i++ {
		p := snap.Processes[0]
		p.PID += int32(i)
		snap.Processes = append(snap.Processes, p)
	}
	c = CorrelateLiveHost("host-a", snap, 101_000)
	if c.ObservedRSSBytes != nil || c.RSSContributorCount != 3 || !slices.Contains(c.Limitations, "rss_sum_overflow") {
		t.Fatal(c)
	}
}

func BenchmarkHostContext(b *testing.B) {
	for _, count := range []int{100, MaxEvidenceSamples} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			snap := hostContextFixture()
			for i := 1; i < count; i++ {
				p := snap.Processes[0]
				p.PID += int32(i)
				snap.Processes = append(snap.Processes, p)
			}
			for b.Loop() {
				CorrelateLiveHost("host-a", snap, 101_000)
			}
		})
	}
}

func TestHostContextNativeStatesAndAvailability(t *testing.T) {
	for _, state := range []string{"normal", "warn", "critical", "nominal", "moderate", "heavy", "trapping", "sleeping", "unknown"} {
		snap := hostContextFixture()
		snap.Host.MemoryPressureLevel = telemetry.StringAvailable(state, 99_000, "sysctl")
		snap.Host.ThermalState = telemetry.StringAvailable(state, 99_000, "notify")
		c := CorrelateLiveHost("host-a", snap, 101_000)
		if c.Host["memory_pressure_level"].Value != state || c.Host["thermal_state"].Value != state {
			t.Fatal(c.Host)
		}
	}
	for _, availability := range []telemetry.Availability{telemetry.Unsupported, telemetry.ProbeFailed, telemetry.PermissionDenied, telemetry.NotCollected, telemetry.Stale} {
		snap := hostContextFixture()
		snap.Host.ThermalState.Availability = availability
		c := CorrelateLiveHost("host-a", snap, 101_000)
		m := c.Host["thermal_state"]
		if m.Availability != availability || m.Value != nil || m.Source != "notify" {
			t.Fatal(m)
		}
	}
	snap := hostContextFixture()
	snap.Host.SampledAtMs = 90_000
	c := CorrelateLiveHost("host-a", snap, 101_000)
	if c.AlignedProcessCount != 1 {
		t.Fatal("inclusive alignment boundary rejected")
	}
	snap.Host.SampledAtMs--
	c = CorrelateLiveHost("host-a", snap, 101_000)
	if c.AlignedProcessCount != 0 {
		t.Fatal("outside alignment boundary accepted")
	}
}

func TestHostContextFootprint(t *testing.T) {
	snap := hostContextFixture()
	raw, _ := json.Marshal(snap.Host)
	c := CorrelateLiveHost("host-a", snap, 101_000)
	payload, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("host JSON=%d bytes; live context with one process=%d bytes; 30m/5s host payload lower bound=%d bytes", len(raw), len(payload), len(raw)*360)
}
