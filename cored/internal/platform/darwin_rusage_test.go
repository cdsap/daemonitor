//go:build darwin

package platform

import (
	"context"
	"crypto/rand"
	"io"
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestDarwinRusageInfoV4ABIOffsets(t *testing.T) {
	var s darwinRusageInfoV4Struct
	if got := unsafe.Sizeof(s); got != 296 {
		t.Fatalf("sizeof(rusage_info_v4) = %d, want 296", got)
	}
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"ri_phys_footprint", unsafe.Offsetof(s.PhysFootprint), 72},
		{"ri_diskio_bytesread", unsafe.Offsetof(s.DiskIOBytesRead), 144},
		{"ri_diskio_byteswritten", unsafe.Offsetof(s.DiskIOBytesWritten), 152},
		{"ri_lifetime_max_phys_footprint", unsafe.Offsetof(s.LifetimeMaxPhysFootprint), 240},
	}
	for _, tc := range checks {
		if tc.got != tc.want {
			t.Errorf("offsetof(%s) = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestDarwinCollectProcessPopulatesRusageMetricsWithoutCGO(t *testing.T) {
	metrics := New().CollectProcess(context.Background(), telemetry.ProcessIdentity{PID: int32(os.Getpid())})
	if metrics.PhysicalFootprintBytes.Availability != telemetry.Available || metrics.PhysicalFootprintBytes.Value == nil || *metrics.PhysicalFootprintBytes.Value <= 0 {
		t.Fatalf("PhysicalFootprintBytes = %+v, want Available > 0", metrics.PhysicalFootprintBytes)
	}
	if metrics.PeakResidentBytes.Availability != telemetry.Available || metrics.PeakResidentBytes.Value == nil || *metrics.PeakResidentBytes.Value < *metrics.PhysicalFootprintBytes.Value {
		t.Fatalf("PeakResidentBytes = %+v, want Available >= footprint (%d)", metrics.PeakResidentBytes, *metrics.PhysicalFootprintBytes.Value)
	}
	if metrics.DiskReadBytesTotal.Availability != telemetry.Available || metrics.DiskReadBytesTotal.Value == nil {
		t.Fatalf("DiskReadBytesTotal = %+v, want Available", metrics.DiskReadBytesTotal)
	}
	if metrics.DiskWriteBytesTotal.Availability != telemetry.Available || metrics.DiskWriteBytesTotal.Value == nil {
		t.Fatalf("DiskWriteBytesTotal = %+v, want Available", metrics.DiskWriteBytesTotal)
	}
}

// Exercise storage I/O rather than accepting gopsutil's unsupported logical zeros.
func TestDarwinDiskCountersWithRealIO(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "disk-io")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := unix.FcntlInt(file.Fd(), unix.F_NOCACHE, 1); err != nil {
		t.Fatal(err)
	}
	collect := func() telemetry.ProcessPlatformMetrics {
		return New().CollectProcess(context.Background(), telemetry.ProcessIdentity{PID: int32(os.Getpid())})
	}
	before := collect()
	block := make([]byte, 8*1024*1024)
	if _, err := rand.Read(block); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(block); err != nil {
		t.Fatal(err)
	}
	if err := file.Sync(); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, file); err != nil {
		t.Fatal(err)
	}
	after := collect()
	for name, pair := range map[string][2]telemetry.IntMetric{
		"read":  {before.DiskReadBytesTotal, after.DiskReadBytesTotal},
		"write": {before.DiskWriteBytesTotal, after.DiskWriteBytesTotal},
	} {
		if pair[0].Value == nil || pair[1].Value == nil || *pair[1].Value <= *pair[0].Value {
			t.Fatalf("disk %s did not increase: %+v -> %+v", name, pair[0], pair[1])
		}
		t.Logf("disk %s delta = %d bytes", name, *pair[1].Value-*pair[0].Value)
	}
	if after.LogicalReadBytesTotal.Value != nil || after.LogicalWriteBytesTotal.Value != nil {
		t.Fatal("unsupported logical counters must remain unavailable")
	}
}

func TestDarwinCapabilitiesAdvertisePhysicalFootprintAndPeakResident(t *testing.T) {
	caps := New().Capabilities()
	byName := map[string]telemetry.Availability{}
	for _, c := range caps {
		byName[c.MetricName] = c.Availability
	}
	for _, name := range []string{
		"process.memory.physical_footprint_bytes",
		"process.memory.peak_resident_bytes",
		"process.io.disk_read_bytes_total",
		"process.io.disk_write_bytes_total",
		"host.memory.swap_total_bytes",
		"host.memory.swap_used_bytes",
		"host.memory.pressure_level",
		"host.thermal.state",
	} {
		if byName[name] != telemetry.Available {
			t.Errorf("capability %s = %q, want %q", name, byName[name], telemetry.Available)
		}
	}
}

func TestDarwinCollectHostPopulatesPressureThermalAndSwapWithoutCGO(t *testing.T) {
	host := New().CollectHost(context.Background())
	if host.MemoryPressureLevel.Availability != telemetry.Available || host.MemoryPressureLevel.Value == nil || *host.MemoryPressureLevel.Value == "" {
		t.Fatalf("MemoryPressureLevel = %+v, want Available non-empty", host.MemoryPressureLevel)
	}
	if host.ThermalState.Availability != telemetry.Available || host.ThermalState.Value == nil || *host.ThermalState.Value == "" {
		t.Fatalf("ThermalState = %+v, want Available non-empty", host.ThermalState)
	}
	t.Logf("host scope=%s pressure=%s source=%s observed=%d thermal=%s source=%s observed=%d",
		host.Scope, *host.MemoryPressureLevel.Value, host.MemoryPressureLevel.Source, host.MemoryPressureLevel.SampledAtMs,
		*host.ThermalState.Value, host.ThermalState.Source, host.ThermalState.SampledAtMs)
	if host.Scope != telemetry.ScopeHost || host.MemoryPressureLevel.SampledAtMs <= 0 || host.ThermalState.SampledAtMs <= 0 {
		t.Fatalf("missing host scope or observation times: %+v", host)
	}

	if host.SwapTotalBytes.Availability != telemetry.Available || host.SwapTotalBytes.Value == nil {
		t.Fatalf("SwapTotalBytes = %+v, want Available", host.SwapTotalBytes)
	}
	if host.SwapUsedBytes.Availability != telemetry.Available || host.SwapUsedBytes.Value == nil {
		t.Fatalf("SwapUsedBytes = %+v, want Available", host.SwapUsedBytes)
	}
}
