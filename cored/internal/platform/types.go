package platform

import (
	"context"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

// PlatformCollector is the OS-specific adapter for process and host telemetry.
type PlatformCollector interface {
	CollectProcess(ctx context.Context, process telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics
	CollectHost(ctx context.Context) telemetry.HostMetrics
	Capabilities() []telemetry.MetricCapability
}

func unavailableResources(scope telemetry.ResourceScope, a telemetry.Availability, source string) telemetry.ResourceMetrics {
	return telemetry.ResourceMetrics{Scope: scope,
		CPUQuotaCores: telemetry.RealUnavailable(a, source), CPUUsageSecondsTotal: telemetry.RealUnavailable(a, source), CPUThrottledSecondsTotal: telemetry.RealUnavailable(a, source),
		MemoryCurrentBytes: telemetry.IntUnavailable(a, source), MemoryLimitBytes: telemetry.IntUnavailable(a, source), MemoryOOMTotal: telemetry.IntUnavailable(a, source), MemoryOOMKillTotal: telemetry.IntUnavailable(a, source),
		CommitUsedBytes: telemetry.IntUnavailable(a, source), CommitLimitBytes: telemetry.IntUnavailable(a, source), JobCPUTimeSecondsTotal: telemetry.RealUnavailable(a, source), JobMemoryUsageBytes: telemetry.IntUnavailable(a, source), JobProcessCount: telemetry.IntUnavailable(a, source)}
}

func unavailablePSI(a telemetry.Availability, source string) telemetry.SomePSI {
	return telemetry.SomePSI{SomeAvg10: telemetry.RealUnavailable(a, source), SomeAvg60: telemetry.RealUnavailable(a, source), SomeAvg300: telemetry.RealUnavailable(a, source), FullAvg10: telemetry.RealUnavailable(a, source), FullAvg60: telemetry.RealUnavailable(a, source), FullAvg300: telemetry.RealUnavailable(a, source)}
}
