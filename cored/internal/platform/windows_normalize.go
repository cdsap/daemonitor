package platform

import "github.com/cdsap/daemonitor/cored/internal/telemetry"

// normalizeWindowsProcessMetrics aligns collected values with Windows capabilities:
// no fabricated minor/major fault split, and handle counts instead of POSIX FDs.
func normalizeWindowsProcessMetrics(m telemetry.ProcessPlatformMetrics) telemetry.ProcessPlatformMetrics {
	// GetProcessIoCounters reports transfer bytes and operation counts, not a
	// separate storage-I/O family. Keep the latter null instead of exposing
	// gopsutil's zero-value fields as real counters.
	m.DiskReadBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, "GetProcessIoCounters")
	m.DiskWriteBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, "GetProcessIoCounters")
	m.MinorPageFaultsTotal = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	m.MajorPageFaultsTotal = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	if m.OpenDescriptorsCount.Availability == telemetry.Available && m.OpenDescriptorsCount.Value != nil {
		m.HandlesCount = telemetry.IntAvailable(*m.OpenDescriptorsCount.Value, m.SampledAtMs, sourceGopsutil)
	} else if m.HandlesCount.Availability != telemetry.Available {
		m.HandlesCount = telemetry.IntUnavailable(telemetry.NotCollected, "GetProcessHandleCount")
	}
	m.OpenDescriptorsCount = telemetry.IntUnavailable(telemetry.Unsupported, sourceGopsutil)
	return m
}
