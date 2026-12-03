package platform

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestNormalizeWindowsProcessMetrics(t *testing.T) {
	in := telemetry.ProcessPlatformMetrics{
		SampledAtMs:          100,
		MinorPageFaultsTotal: telemetry.IntAvailable(3, 100, sourceGopsutil),
		MajorPageFaultsTotal: telemetry.IntAvailable(0, 100, sourceGopsutil),
		PageFaultsTotal:      telemetry.IntAvailable(3, 100, sourceGopsutil),
		OpenDescriptorsCount: telemetry.IntAvailable(42, 100, sourceGopsutil),
	}
	out := normalizeWindowsProcessMetrics(in)
	if out.MinorPageFaultsTotal.Availability != telemetry.Unsupported || out.MinorPageFaultsTotal.Value != nil {
		t.Fatalf("minor=%+v", out.MinorPageFaultsTotal)
	}
	if out.MajorPageFaultsTotal.Availability != telemetry.Unsupported || out.MajorPageFaultsTotal.Value != nil {
		t.Fatalf("major=%+v", out.MajorPageFaultsTotal)
	}
	if out.PageFaultsTotal.Availability != telemetry.Available || out.PageFaultsTotal.Value == nil || *out.PageFaultsTotal.Value != 3 {
		t.Fatalf("total=%+v", out.PageFaultsTotal)
	}
	if out.OpenDescriptorsCount.Availability != telemetry.Unsupported || out.OpenDescriptorsCount.Value != nil {
		t.Fatalf("open_descriptors=%+v", out.OpenDescriptorsCount)
	}
	if out.DiskReadBytesTotal.Availability != telemetry.Unsupported || out.DiskReadBytesTotal.Value != nil {
		t.Fatalf("disk_read=%+v", out.DiskReadBytesTotal)
	}
	if out.DiskWriteBytesTotal.Availability != telemetry.Unsupported || out.DiskWriteBytesTotal.Value != nil {
		t.Fatalf("disk_write=%+v", out.DiskWriteBytesTotal)
	}
	if out.HandlesCount.Availability != telemetry.Available || out.HandlesCount.Value == nil || *out.HandlesCount.Value != 42 {
		t.Fatalf("handles=%+v", out.HandlesCount)
	}
}
