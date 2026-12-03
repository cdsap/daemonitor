package platform

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

const sourceGopsutil = "gopsutil"

// collectProcessGopsutil gathers portable process metrics via gopsutil.
// Platform-specific fields that gopsutil does not expose remain Unsupported.
func collectProcessGopsutil(ctx context.Context, id telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics {
	now := time.Now().UnixMilli()
	out := telemetry.ProcessPlatformMetrics{
		Identity:      id,
		SampledAtMs:   now,
		ResourceScope: telemetry.ScopeProcess,
	}
	out.Resource = unavailableResources(telemetry.ScopeProcess, telemetry.NotCollected, sourceGopsutil)
	markUnsupportedPlatformExtras(&out)

	p, err := process.NewProcessWithContext(ctx, id.PID)
	if err != nil {
		failProcess(&out, telemetry.ProbeFailed)
		return out
	}

	if create, err := p.CreateTimeWithContext(ctx); err == nil && create > 0 {
		if id.CreateTimeMs > 0 && abs64(create-id.CreateTimeMs) > 1000 {
			failProcess(&out, telemetry.Stale)
			out.Identity.CreateTimeMs = create
			return out
		}
		out.Identity.CreateTimeMs = create
	}

	if memInfo, err := p.MemoryInfoWithContext(ctx); err == nil && memInfo != nil {
		out.ResidentBytes = telemetry.IntAvailable(int64(memInfo.RSS), now, sourceGopsutil)
		out.VirtualBytes = telemetry.IntAvailable(int64(memInfo.VMS), now, sourceGopsutil)
		out.SwapBytes = telemetry.IntAvailable(int64(memInfo.Swap), now, sourceGopsutil)
	} else {
		out.ResidentBytes = telemetry.IntUnavailable(telemetry.ProbeFailed, sourceGopsutil)
		out.VirtualBytes = telemetry.IntUnavailable(telemetry.ProbeFailed, sourceGopsutil)
		out.SwapBytes = telemetry.IntUnavailable(telemetry.ProbeFailed, sourceGopsutil)
	}

	if v, err := p.NumThreadsWithContext(ctx); err == nil {
		out.ThreadCount = telemetry.IntAvailable(int64(v), now, sourceGopsutil)
	} else {
		out.ThreadCount = telemetry.IntUnavailable(telemetry.ProbeFailed, sourceGopsutil)
	}

	if io, err := p.IOCountersWithContext(ctx); err == nil && io != nil {
		out.LogicalReadBytesTotal, out.LogicalWriteBytesTotal,
			out.DiskReadBytesTotal, out.DiskWriteBytesTotal,
			out.ReadOperationsTotal, out.WriteOperationsTotal = ioMetricsFromCounters(*io, now)
	} else {
		a := mapOptionalErr(err)
		out.LogicalReadBytesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
		out.LogicalWriteBytesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
		out.ReadOperationsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
		out.WriteOperationsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	}
	if out.DiskReadBytesTotal.Availability == "" {
		out.DiskReadBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
		out.DiskWriteBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	}

	if faults, err := p.PageFaultsWithContext(ctx); err == nil && faults != nil {
		out.MinorPageFaultsTotal = telemetry.IntAvailable(int64(faults.MinorFaults), now, sourceGopsutil)
		out.MajorPageFaultsTotal = telemetry.IntAvailable(int64(faults.MajorFaults), now, sourceGopsutil)
		total := int64(faults.MinorFaults + faults.MajorFaults)
		out.PageFaultsTotal = telemetry.IntAvailable(total, now, sourceGopsutil)
	} else {
		a := mapOptionalErr(err)
		out.MinorPageFaultsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
		out.MajorPageFaultsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
		out.PageFaultsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	}

	if switches, err := p.NumCtxSwitchesWithContext(ctx); err == nil && switches != nil {
		out.VoluntaryContextSwitchesTotal = telemetry.IntAvailable(switches.Voluntary, now, sourceGopsutil)
		out.InvoluntaryContextSwitchesTotal = telemetry.IntAvailable(switches.Involuntary, now, sourceGopsutil)
	} else {
		a := mapOptionalErr(err)
		out.VoluntaryContextSwitchesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
		out.InvoluntaryContextSwitchesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	}

	if v, err := p.NumFDsWithContext(ctx); err == nil {
		out.OpenDescriptorsCount = telemetry.IntAvailable(int64(v), now, sourceGopsutil)
	} else {
		out.OpenDescriptorsCount = telemetry.IntUnavailable(mapOptionalErr(err), sourceGopsutil)
	}

	if times, err := p.TimesWithContext(ctx); err == nil && times != nil {
		out.CPUUserSecondsTotal = telemetry.RealAvailable(times.User, now, sourceGopsutil)
		out.CPUSystemSecondsTotal = telemetry.RealAvailable(times.System, now, sourceGopsutil)
		out.CPUTotalSecondsTotal = telemetry.RealAvailable(times.User+times.System, now, sourceGopsutil)
	} else {
		a := mapOptionalErr(err)
		out.CPUUserSecondsTotal = telemetry.RealUnavailable(a, sourceGopsutil)
		out.CPUSystemSecondsTotal = telemetry.RealUnavailable(a, sourceGopsutil)
		out.CPUTotalSecondsTotal = telemetry.RealUnavailable(a, sourceGopsutil)
	}

	return out
}

func ioMetricsFromCounters(io process.IOCountersStat, sampledAtMs int64) (telemetry.IntMetric, telemetry.IntMetric, telemetry.IntMetric, telemetry.IntMetric, telemetry.IntMetric, telemetry.IntMetric) {
	return telemetry.IntAvailable(int64(io.ReadBytes), sampledAtMs, sourceGopsutil),
		telemetry.IntAvailable(int64(io.WriteBytes), sampledAtMs, sourceGopsutil),
		telemetry.IntAvailable(int64(io.DiskReadBytes), sampledAtMs, sourceGopsutil),
		telemetry.IntAvailable(int64(io.DiskWriteBytes), sampledAtMs, sourceGopsutil),
		telemetry.IntAvailable(int64(io.ReadCount), sampledAtMs, sourceGopsutil),
		telemetry.IntAvailable(int64(io.WriteCount), sampledAtMs, sourceGopsutil)
}

func collectHostGopsutil(ctx context.Context) telemetry.HostMetrics {
	now := time.Now().UnixMilli()
	out := telemetry.HostMetrics{SampledAtMs: now, Scope: telemetry.ScopeHost}
	out.Resource = unavailableResources(telemetry.ScopeHost, telemetry.NotCollected, sourceGopsutil)
	out.CommitUsedBytes = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.CommitLimitBytes = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.MemoryPressureLevel = telemetry.StringUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.ThermalState = telemetry.StringUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.PSICPU = unavailablePSI(telemetry.Unsupported, sourceGopsutil)
	out.PSIMemory = unavailablePSI(telemetry.Unsupported, sourceGopsutil)
	out.PSIIO = unavailablePSI(telemetry.Unsupported, sourceGopsutil)

	n, err := cpu.CountsWithContext(ctx, true)
	if err != nil || n <= 0 {
		n = runtime.NumCPU()
	}
	if n > 0 {
		out.LogicalProcessors = telemetry.IntAvailable(int64(n), now, sourceGopsutil)
	} else {
		out.LogicalProcessors = telemetry.IntUnavailable(telemetry.ProbeFailed, sourceGopsutil)
	}

	if usage, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(usage) > 0 {
		out.CPUUsagePercent = telemetry.RealAvailable(usage[0], now, sourceGopsutil)
	} else {
		out.CPUUsagePercent = telemetry.RealUnavailable(mapOptionalErr(err), sourceGopsutil)
	}

	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		out.MemoryTotalBytes = telemetry.IntAvailable(int64(vm.Total), now, sourceGopsutil)
		out.MemoryAvailableBytes = telemetry.IntAvailable(int64(vm.Available), now, sourceGopsutil)
		out.MemoryUsedBytes = telemetry.IntAvailable(int64(vm.Used), now, sourceGopsutil)
	} else {
		a := mapOptionalErr(err)
		out.MemoryTotalBytes = telemetry.IntUnavailable(a, sourceGopsutil)
		out.MemoryAvailableBytes = telemetry.IntUnavailable(a, sourceGopsutil)
		out.MemoryUsedBytes = telemetry.IntUnavailable(a, sourceGopsutil)
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil && sw != nil {
		out.SwapTotalBytes = telemetry.IntAvailable(int64(sw.Total), now, sourceGopsutil)
		out.SwapUsedBytes = telemetry.IntAvailable(int64(sw.Used), now, sourceGopsutil)
	} else {
		a := mapOptionalErr(err)
		out.SwapTotalBytes = telemetry.IntUnavailable(a, sourceGopsutil)
		out.SwapUsedBytes = telemetry.IntUnavailable(a, sourceGopsutil)
	}
	if avg, err := load.AvgWithContext(ctx); err == nil && avg != nil {
		out.Load1 = telemetry.RealAvailable(avg.Load1, now, sourceGopsutil)
		out.Load5 = telemetry.RealAvailable(avg.Load5, now, sourceGopsutil)
		out.Load15 = telemetry.RealAvailable(avg.Load15, now, sourceGopsutil)
	} else {
		a := mapOptionalErr(err)
		out.Load1, out.Load5, out.Load15 = telemetry.RealUnavailable(a, sourceGopsutil), telemetry.RealUnavailable(a, sourceGopsutil), telemetry.RealUnavailable(a, sourceGopsutil)
	}
	return out
}

func baseCapabilities() []telemetry.MetricCapability {
	plat := runtime.GOOS
	cap := func(name, unit, desc string, a telemetry.Availability) telemetry.MetricCapability {
		return telemetry.MetricCapability{
			MetricName: name, Availability: a, Unit: unit,
			Source: sourceGopsutil, Platform: plat, Description: desc,
		}
	}
	return []telemetry.MetricCapability{
		cap("process.memory.resident_bytes", "bytes", "Resident / working-set memory", telemetry.Available),
		cap("process.memory.virtual_bytes", "bytes", "Virtual address space", telemetry.Available),
		cap("process.memory.swap_bytes", "bytes", "Process swap / pagefile association when exposed", telemetry.Available),
		cap("process.memory.physical_footprint_bytes", "bytes", "macOS physical footprint", telemetry.Unsupported),
		cap("process.memory.proportional_bytes", "bytes", "Linux PSS", telemetry.Unsupported),
		cap("process.memory.private_committed_bytes", "bytes", "Private committed memory", telemetry.Unsupported),
		cap("process.memory.peak_resident_bytes", "bytes", "Peak resident / working set", telemetry.Unsupported),
		cap("process.threads.count", "count", "Thread count", telemetry.Available),
		cap("process.io.logical_read_bytes_total", "bytes", "Logical read bytes", telemetry.Available),
		cap("process.io.logical_write_bytes_total", "bytes", "Logical write bytes", telemetry.Available),
		cap("process.io.disk_read_bytes_total", "bytes", "Storage read bytes", telemetry.Unsupported),
		cap("process.io.disk_write_bytes_total", "bytes", "Storage write bytes", telemetry.Unsupported),
		cap("process.io.read_operations_total", "count", "Read operations", telemetry.Available),
		cap("process.io.write_operations_total", "count", "Write operations", telemetry.Available),
		cap("process.page_faults.minor_total", "count", "Minor page faults", telemetry.Available),
		cap("process.page_faults.major_total", "count", "Major page faults", telemetry.Available),
		cap("process.context_switches.voluntary_total", "count", "Voluntary context switches", telemetry.Available),
		cap("process.context_switches.involuntary_total", "count", "Involuntary context switches", telemetry.Available),
		cap("process.open_descriptors.count", "count", "Open file descriptors", telemetry.Available),
		cap("process.handles.count", "count", "Windows handle count", telemetry.Unsupported),
		cap("process.cpu.user_seconds_total", "seconds", "Cumulative user CPU time", telemetry.Available),
		cap("process.cpu.system_seconds_total", "seconds", "Cumulative system CPU time", telemetry.Available),
		cap("process.cpu.total_seconds_total", "seconds", "Cumulative total CPU time", telemetry.Available),
		cap("host.cpu.logical_processors", "count", "Logical host processors", telemetry.Available),
		cap("host.cpu.usage_percent", "percent", "Host CPU usage percent", telemetry.Available),
		cap("host.memory.total_bytes", "bytes", "Host memory total", telemetry.Available),
		cap("host.memory.available_bytes", "bytes", "Host memory available", telemetry.Available),
		cap("host.memory.used_bytes", "bytes", "Host memory used", telemetry.Available),
		cap("host.memory.swap_total_bytes", "bytes", "Host swap total", telemetry.Available),
		cap("host.memory.swap_used_bytes", "bytes", "Host swap used", telemetry.Available),
		cap("host.memory.pressure_level", "level", "Host memory pressure level", telemetry.Unsupported),
		cap("host.thermal.state", "level", "Host thermal pressure state", telemetry.Unsupported),
		cap("host.memory.commit_used_bytes", "bytes", "Committed virtual memory in use", telemetry.Unsupported),
		cap("host.memory.commit_limit_bytes", "bytes", "Committed virtual memory limit", telemetry.Unsupported),
		cap("host.load.1", "load", "One-minute load average", telemetry.Unsupported),
		cap("host.load.5", "load", "Five-minute load average", telemetry.Unsupported),
		cap("host.load.15", "load", "Fifteen-minute load average", telemetry.Unsupported),
		cap("host.psi.cpu.some", "percent", "CPU pressure some average", telemetry.Unsupported),
		cap("host.psi.memory.some", "percent", "Memory pressure some average", telemetry.Unsupported),
		cap("host.psi.memory.full", "percent", "Memory pressure full average", telemetry.Unsupported),
		cap("host.psi.io.some", "percent", "I/O pressure some average", telemetry.Unsupported),
		cap("container.cpu.quota_cores", "cores", "Target process cgroup CPU quota", telemetry.Unsupported),
		cap("container.cpu.usage_seconds_total", "seconds", "Target process cgroup CPU usage", telemetry.Unsupported),
		cap("container.cpu.throttled_seconds_total", "seconds", "Target process cgroup throttled CPU", telemetry.Unsupported),
		cap("container.memory.current_bytes", "bytes", "Target process cgroup memory current", telemetry.Unsupported),
		cap("container.memory.limit_bytes", "bytes", "Target process cgroup memory limit", telemetry.Unsupported),
		cap("container.memory.events.oom_total", "count", "Target process cgroup OOM events", telemetry.Unsupported),
		cap("container.memory.events.oom_kill_total", "count", "Target process cgroup OOM kills", telemetry.Unsupported),
		cap("job.cpu.limit", "seconds", "Windows Job Object CPU limit", telemetry.Unsupported),
		cap("job.cpu.time_seconds_total", "seconds", "Windows Job Object CPU time", telemetry.Unsupported),
		cap("job.memory.limit_bytes", "bytes", "Windows Job Object memory limit", telemetry.Unsupported),
		cap("job.memory.usage_bytes", "bytes", "Windows Job Object memory usage", telemetry.Unsupported),
		cap("job.process_count", "count", "Windows Job Object process count", telemetry.Unsupported),
	}
}

func markUnsupportedPlatformExtras(out *telemetry.ProcessPlatformMetrics) {
	out.PhysicalFootprintBytes = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.ProportionalBytes = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.PrivateCommittedBytes = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.PeakResidentBytes = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.HandlesCount = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
}

func failProcess(out *telemetry.ProcessPlatformMetrics, a telemetry.Availability) {
	out.ResidentBytes = telemetry.IntUnavailable(a, sourceGopsutil)
	out.VirtualBytes = telemetry.IntUnavailable(a, sourceGopsutil)
	out.SwapBytes = telemetry.IntUnavailable(a, sourceGopsutil)
	out.ThreadCount = telemetry.IntUnavailable(a, sourceGopsutil)
	out.LogicalReadBytesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.LogicalWriteBytesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.DiskReadBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.DiskWriteBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	out.ReadOperationsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.WriteOperationsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.MinorPageFaultsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.MajorPageFaultsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.PageFaultsTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.VoluntaryContextSwitchesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.InvoluntaryContextSwitchesTotal = telemetry.IntUnavailable(a, sourceGopsutil)
	out.OpenDescriptorsCount = telemetry.IntUnavailable(a, sourceGopsutil)
	out.CPUUserSecondsTotal = telemetry.RealUnavailable(a, sourceGopsutil)
	out.CPUSystemSecondsTotal = telemetry.RealUnavailable(a, sourceGopsutil)
	out.CPUTotalSecondsTotal = telemetry.RealUnavailable(a, sourceGopsutil)
}

func mapOptionalErr(err error) telemetry.Availability {
	if err == nil {
		return telemetry.ProbeFailed
	}
	msg := err.Error()
	if strings.Contains(strings.ToLower(msg), "not implement") || strings.Contains(strings.ToLower(msg), "unsupported") {
		return telemetry.Unsupported
	}
	if strings.Contains(strings.ToLower(msg), "permission") || strings.Contains(strings.ToLower(msg), "access denied") {
		return telemetry.PermissionDenied
	}
	return telemetry.ProbeFailed
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func setCapability(caps []telemetry.MetricCapability, name string, a telemetry.Availability, source, desc string) {
	for i := range caps {
		if caps[i].MetricName == name {
			caps[i].Availability = a
			if source != "" {
				caps[i].Source = source
			}
			if desc != "" {
				caps[i].Description = desc
			}
			return
		}
	}
}
