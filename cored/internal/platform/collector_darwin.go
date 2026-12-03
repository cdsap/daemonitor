//go:build darwin

package platform

import (
	"context"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

type darwinCollector struct{}

// New returns the macOS platform collector.
func New() PlatformCollector { return darwinCollector{} }

func (darwinCollector) CollectProcess(ctx context.Context, process telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics {
	out := collectProcessGopsutil(ctx, process)
	// macOS gopsutil exposes zero-valued generic I/O fields even though the
	// native process API has disk counters. Do not publish those zeros as
	// logical I/O or let them obscure the native disk measurements.
	out.LogicalReadBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, "macOS does not expose logical process I/O")
	out.LogicalWriteBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, "macOS does not expose logical process I/O")
	rusage := collectDarwinRusage(process.PID, out.SampledAtMs)
	out.DiskReadBytesTotal = rusage.diskRead
	out.DiskWriteBytesTotal = rusage.diskWrite
	out.PhysicalFootprintBytes = rusage.physFootprint
	out.PeakResidentBytes = rusage.peakResident
	return out
}

func (darwinCollector) CollectHost(ctx context.Context) telemetry.HostMetrics {
	out := collectHostGopsutil(ctx)
	out.MemoryPressureLevel, out.ThermalState = collectDarwinHostContext(out.SampledAtMs)
	return out
}

func (darwinCollector) Capabilities() []telemetry.MetricCapability {
	caps := baseCapabilities()
	setCapability(caps, "process.memory.physical_footprint_bytes", telemetry.Available, "proc_pid_rusage",
		"macOS ri_phys_footprint via proc_pid_rusage")
	setCapability(caps, "process.memory.peak_resident_bytes", telemetry.Available, "proc_pid_rusage",
		"macOS ri_lifetime_max_phys_footprint via proc_pid_rusage")
	setCapability(caps, "process.io.disk_read_bytes_total", telemetry.Available, "proc_pid_rusage",
		"macOS storage bytes read via proc_pid_rusage")
	setCapability(caps, "process.io.disk_write_bytes_total", telemetry.Available, "proc_pid_rusage",
		"macOS storage bytes written via proc_pid_rusage")
	setCapability(caps, "process.io.logical_read_bytes_total", telemetry.Unsupported, "proc_pid_rusage",
		"macOS proc_pid_rusage exposes disk I/O, not logical read bytes")
	setCapability(caps, "process.io.logical_write_bytes_total", telemetry.Unsupported, "proc_pid_rusage",
		"macOS proc_pid_rusage exposes disk I/O, not logical write bytes")
	setCapability(caps, "process.handles.count", telemetry.Unsupported, "", "")
	setCapability(caps, "host.memory.pressure_level", telemetry.Available, "sysctl:kern.memorystatus_vm_pressure_level",
		"macOS VM memory pressure level (normal/warn/critical)")
	setCapability(caps, "host.thermal.state", telemetry.Available, "notify:thermalpressurelevel",
		"macOS thermal pressure level (nominal/moderate/heavy/trapping/sleeping)")
	return caps
}
