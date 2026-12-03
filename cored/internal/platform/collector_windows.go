//go:build windows

package platform

import (
	"context"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

type windowsCollector struct{}

// New returns the Windows platform collector.
func New() PlatformCollector { return windowsCollector{} }

func (windowsCollector) CollectProcess(ctx context.Context, process telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics {
	return normalizeWindowsProcessMetrics(collectProcessGopsutil(ctx, process))
}

func (windowsCollector) CollectHost(ctx context.Context) telemetry.HostMetrics {
	out := collectHostGopsutil(ctx)
	used, limit := collectWindowsCommit(out.SampledAtMs)
	out.CommitUsedBytes, out.CommitLimitBytes = used, limit
	out.Resource.CommitUsedBytes, out.Resource.CommitLimitBytes = used, limit
	return out
}

func (windowsCollector) Capabilities() []telemetry.MetricCapability {
	caps := baseCapabilities()
	setCapability(caps, "job.cpu.limit", telemetry.NotCollected, "Windows Job Object", "Read-only query for an existing target Job Object; no job is created")
	setCapability(caps, "job.cpu.time_seconds_total", telemetry.NotCollected, "Windows Job Object", "Read-only query for an existing target Job Object; no job is created")
	setCapability(caps, "job.memory.limit_bytes", telemetry.NotCollected, "Windows Job Object", "Read-only query for an existing target Job Object; no job is created")
	setCapability(caps, "job.memory.usage_bytes", telemetry.NotCollected, "Windows Job Object", "Read-only query for an existing target Job Object; no job is created")
	setCapability(caps, "job.process_count", telemetry.NotCollected, "Windows Job Object", "Read-only query for an existing target Job Object; no job is created")
	setCapability(caps, "host.memory.commit_used_bytes", telemetry.Available, "GlobalMemoryStatusEx", "Windows system commit usage")
	setCapability(caps, "host.memory.commit_limit_bytes", telemetry.Available, "GlobalMemoryStatusEx", "Windows system commit limit")
	setCapability(caps, "process.memory.private_committed_bytes", telemetry.NotCollected, "GetProcessMemoryInfo", "")
	setCapability(caps, "process.memory.peak_resident_bytes", telemetry.NotCollected, "GetProcessMemoryInfo", "")
	setCapability(caps, "process.handles.count", telemetry.Available, sourceGopsutil,
		"Windows handle count via GetProcessHandleCount; it is not a POSIX FD count")
	setCapability(caps, "process.open_descriptors.count", telemetry.Unsupported, "",
		"POSIX open descriptors are not equivalent to Windows handles")
	setCapability(caps, "process.memory.physical_footprint_bytes", telemetry.Unsupported, "", "")
	setCapability(caps, "process.memory.proportional_bytes", telemetry.Unsupported, "", "")
	setCapability(caps, "process.page_faults.minor_total", telemetry.Unsupported, "",
		"Windows exposes total page faults without a reliable minor/major split")
	setCapability(caps, "process.page_faults.major_total", telemetry.Unsupported, "",
		"Windows exposes total page faults without a reliable minor/major split")
	return caps
}
