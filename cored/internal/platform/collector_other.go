//go:build !darwin && !linux && !windows

package platform

import (
	"context"
	"runtime"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

type unsupportedCollector struct{}

// New returns a stub collector for unsupported operating systems.
func New() PlatformCollector { return unsupportedCollector{} }

func (unsupportedCollector) CollectProcess(_ context.Context, id telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics {
	m := telemetry.ProcessPlatformMetrics{Identity: id}
	m.ResidentBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.VirtualBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.SwapBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.PhysicalFootprintBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.ProportionalBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.PrivateCommittedBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.PeakResidentBytes = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.ThreadCount = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.LogicalReadBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.LogicalWriteBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.DiskReadBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.DiskWriteBytesTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.ReadOperationsTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.WriteOperationsTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.MinorPageFaultsTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.MajorPageFaultsTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.PageFaultsTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.VoluntaryContextSwitchesTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.InvoluntaryContextSwitchesTotal = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.OpenDescriptorsCount = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.HandlesCount = telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.CPUUserSecondsTotal = telemetry.RealUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.CPUSystemSecondsTotal = telemetry.RealUnavailable(telemetry.Unsupported, runtime.GOOS)
	m.CPUTotalSecondsTotal = telemetry.RealUnavailable(telemetry.Unsupported, runtime.GOOS)
	return m
}

func (unsupportedCollector) CollectHost(_ context.Context) telemetry.HostMetrics {
	return telemetry.HostMetrics{
		Scope:                telemetry.ScopeHost,
		LogicalProcessors:    telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS),
		CPUUsagePercent:      telemetry.RealUnavailable(telemetry.Unsupported, runtime.GOOS),
		MemoryTotalBytes:     telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS),
		MemoryAvailableBytes: telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS),
		MemoryUsedBytes:      telemetry.IntUnavailable(telemetry.Unsupported, runtime.GOOS),
		Resource:             unavailableResources(telemetry.ScopeHost, telemetry.Unsupported, runtime.GOOS),
	}
}

func (unsupportedCollector) Capabilities() []telemetry.MetricCapability {
	return []telemetry.MetricCapability{{
		MetricName:   "platform",
		Availability: telemetry.Unsupported,
		Platform:     runtime.GOOS,
		Description:  "No first-class platform collector for this GOOS",
	}}
}
