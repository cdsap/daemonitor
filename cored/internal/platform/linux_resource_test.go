//go:build linux

package platform

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestCgroupMetricParsers(t *testing.T) {
	if got := microsMetric("2500000", 42); got.Value == nil || *got.Value != 2.5 {
		t.Fatalf("microsMetric=%+v", got)
	}
	if got := parseIntMetric("max", 42, "test"); got.Value != nil || got.Availability != telemetry.ProbeFailed {
		t.Fatalf("invalid integer=%+v", got)
	}
	if got := parseKeyIntMetric(map[string]string{"oom_kill": "3"}, "oom", 42); got.Value != nil || got.Availability != telemetry.NotCollected {
		t.Fatalf("missing key=%+v", got)
	}
}
