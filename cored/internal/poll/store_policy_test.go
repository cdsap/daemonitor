package poll

import (
	"context"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/distribution"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestStoreCollectorKeepsOSMetricsWithoutStartingJVMWorkers(t *testing.T) {
	previous := buildinfo.Distribution
	buildinfo.Distribution = "APP_STORE"
	defer func() { buildinfo.Distribution = previous }()
	c := NewCollector()
	defer c.Close()
	c.Heap.LookPath = func(string) (string, error) { t.Error("external tool lookup"); return "", nil }
	cpu := 12.0
	rows := []model.Process{{PID: 42, StartTimeMs: 1000, Runtime: model.RuntimeJVM, RSSMemoryMB: 512, CPUPercent: &cpu},
		{PID: 43, Runtime: model.RuntimeNative, RSSMemoryMB: 256, CPUPercent: &cpu}}
	c.applyJVMProbes(context.Background(), 2000, rows, []pendingJVM{{idx: 0, pid: 42, startMs: 1000}})
	c.jvmWG.Wait()
	p := rows[0]
	if p.HeapAvailable || p.HeapUsedMB != nil || p.HeapCommittedMB != nil || p.HeapMaxMB != nil || p.HeapSampledAtMs != nil || p.JVMAdvancedSampledAtMs != nil {
		t.Fatalf("invented JVM values: %+v", p)
	}
	if len(p.HeapProbeDiagnostics) != 1 || p.HeapProbeDiagnostics[0].Category != distribution.UnavailableReason {
		t.Fatalf("missing reason: %+v", p.HeapProbeDiagnostics)
	}
	if p.RSSMemoryMB != 512 || *p.CPUPercent != cpu || rows[1].RSSMemoryMB != 256 || *rows[1].CPUPercent != cpu {
		t.Fatal("lost OS metrics")
	}
	if len(c.jvmStates) != 0 {
		t.Fatal("started JVM worker state")
	}
}
