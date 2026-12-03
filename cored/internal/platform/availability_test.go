package platform_test

import (
	"context"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestNewCollectorCapabilities(t *testing.T) {
	c := platform.New()
	caps := c.Capabilities()
	if len(caps) == 0 {
		t.Fatal("expected capabilities")
	}
	seen := map[string]telemetry.Availability{}
	for _, cap := range caps {
		if !cap.Availability.Valid() {
			t.Fatalf("invalid availability for %s: %q", cap.MetricName, cap.Availability)
		}
		seen[cap.MetricName] = cap.Availability
	}
	if _, ok := seen["process.memory.resident_bytes"]; !ok {
		t.Fatal("missing resident_bytes capability")
	}
	for _, name := range []string{
		"host.cpu.usage_percent", "container.cpu.quota_cores", "container.memory.limit_bytes",
		"job.cpu.time_seconds_total", "job.memory.usage_bytes", "job.process_count",
	} {
		if _, ok := seen[name]; !ok {
			t.Fatalf("missing %s capability", name)
		}
	}
}

func TestHostAndResourceScopesNeverFabricateUnavailableValues(t *testing.T) {
	host := platform.New().CollectHost(context.Background())
	if host.Scope != telemetry.ScopeHost {
		t.Fatalf("host scope=%q", host.Scope)
	}
	if host.PSICPU.SomeAvg10.Value != nil && host.PSICPU.SomeAvg10.Availability != telemetry.Available {
		t.Fatalf("host PSI value has inconsistent availability: %+v", host.PSICPU.SomeAvg10)
	}
	process := platform.New().CollectProcess(context.Background(), telemetry.ProcessIdentity{PID: -1})
	if process.ResourceScope != telemetry.ScopeProcess {
		t.Fatalf("process scope=%q", process.ResourceScope)
	}
	if process.Resource.Scope != telemetry.ScopeLinuxCgroup && process.Resource.Scope != telemetry.ScopeProcess {
		t.Fatalf("resource scope=%q", process.Resource.Scope)
	}
	if process.Resource.MemoryLimitBytes.Value != nil && process.Resource.MemoryLimitBytes.Availability != telemetry.Available {
		t.Fatalf("resource value has inconsistent availability: %+v", process.Resource.MemoryLimitBytes)
	}
}
