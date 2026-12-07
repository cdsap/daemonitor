package analysis

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

// These assertions describe the legacy TUI analyzer, not the evidence contract.
// Keep them until the rule migration explicitly replaces the old semantics.
func TestLegacyHeapSamplingCharacterization(t *testing.T) {
	var samples []model.Process
	for i := int64(0); i < 6; i++ {
		used, measured := int64(100), int64(70_000)
		if i == 5 {
			used, measured = 400, 160_000
		}
		p := model.Process{PID: 7, StartTimeMs: 1, SampledAtMs: 10_000 + i*30_000, RSSMemoryMB: 100}
		if i >= 2 {
			p.HeapUsedMB, p.HeapSampledAtMs, p.HeapAvailable = &used, &measured, true
		}
		samples = append(samples, p)
	}
	got := Analyze(samples, 7, 1)
	// Four rows include only two acquisition timestamps; legacy counts all four
	// and divides growth by 150 seconds of RSS history rather than 90 seconds.
	if got.Heap.SampleCount != 4 || !got.Heap.Available || got.Heap.GrowthRateMBPerHour != 7200 {
		t.Fatalf("legacy heap semantics changed: %+v", got.Heap)
	}
}
