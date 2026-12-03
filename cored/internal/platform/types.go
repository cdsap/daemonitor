package platform

import (
	"context"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

// Metric values are shared with the domain without importing native collectors.
type ProcessIdentity = telemetry.ProcessIdentity
type MetricCapability = telemetry.MetricCapability
type ResourceScope = telemetry.ResourceScope
type IntMetric = telemetry.IntMetric
type RealMetric = telemetry.RealMetric
type StringMetric = telemetry.StringMetric
type ProcessPlatformMetrics = telemetry.ProcessPlatformMetrics
type ResourceMetrics = telemetry.ResourceMetrics
type HostMetrics = telemetry.HostMetrics
type SomePSI = telemetry.SomePSI

const (
	ScopeHost        = telemetry.ScopeHost
	ScopeProcess     = telemetry.ScopeProcess
	ScopeLinuxCgroup = telemetry.ScopeLinuxCgroup
)

// PlatformCollector is the OS-specific adapter for process and host telemetry.
type PlatformCollector interface {
	CollectProcess(ctx context.Context, process ProcessIdentity) ProcessPlatformMetrics
	CollectHost(ctx context.Context) HostMetrics
	Capabilities() []MetricCapability
}

// IntAvailable builds an available integer metric.
func IntAvailable(v int64, sampledAtMs int64, source string) IntMetric {
	return IntMetric{Availability: Available, Value: &v, SampledAtMs: sampledAtMs, Source: source}
}

// IntUnavailable builds a null integer metric with the given availability.
func IntUnavailable(a Availability, source string) IntMetric {
	if a == "" || a == Available {
		a = NotCollected
	}
	return IntMetric{Availability: a, Source: source}
}

// RealAvailable builds an available floating-point metric.
func RealAvailable(v float64, sampledAtMs int64, source string) RealMetric {
	return RealMetric{Availability: Available, Value: &v, SampledAtMs: sampledAtMs, Source: source}
}

// RealUnavailable builds a null floating-point metric with the given availability.
func RealUnavailable(a Availability, source string) RealMetric {
	if a == "" || a == Available {
		a = NotCollected
	}
	return RealMetric{Availability: a, Source: source}
}

// StringAvailable builds an available categorical metric.
func StringAvailable(v string, sampledAtMs int64, source string) StringMetric {
	return StringMetric{Availability: Available, Value: &v, SampledAtMs: sampledAtMs, Source: source}
}

// StringUnavailable builds a null categorical metric with the given availability.
func StringUnavailable(a Availability, source string) StringMetric {
	if a == "" || a == Available {
		a = NotCollected
	}
	return StringMetric{Availability: a, Source: source}
}

func unavailableResources(scope ResourceScope, a Availability, source string) ResourceMetrics {
	return ResourceMetrics{Scope: scope,
		CPUQuotaCores: RealUnavailable(a, source), CPUUsageSecondsTotal: RealUnavailable(a, source), CPUThrottledSecondsTotal: RealUnavailable(a, source),
		MemoryCurrentBytes: IntUnavailable(a, source), MemoryLimitBytes: IntUnavailable(a, source), MemoryOOMTotal: IntUnavailable(a, source), MemoryOOMKillTotal: IntUnavailable(a, source),
		CommitUsedBytes: IntUnavailable(a, source), CommitLimitBytes: IntUnavailable(a, source), JobCPUTimeSecondsTotal: RealUnavailable(a, source), JobMemoryUsageBytes: IntUnavailable(a, source), JobProcessCount: IntUnavailable(a, source)}
}

func unavailablePSI(a Availability, source string) SomePSI {
	return SomePSI{SomeAvg10: RealUnavailable(a, source), SomeAvg60: RealUnavailable(a, source), SomeAvg300: RealUnavailable(a, source), FullAvg10: RealUnavailable(a, source), FullAvg60: RealUnavailable(a, source), FullAvg300: RealUnavailable(a, source)}
}
