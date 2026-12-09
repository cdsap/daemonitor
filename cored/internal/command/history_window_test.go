package command

import (
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestHistoryWindowUsesTheCoreClock(t *testing.T) {
	const coreNow int64 = 4_102_444_800_000
	since := historyWindowStart(Options{}, model.Health{ProcessSampledAtMs: coreNow}, true)
	if since != coreNow-15*60*1000 {
		t.Fatalf("since = %d", since)
	}
}

func TestHistoryWindowKeepsTheClientClockWhenHealthFails(t *testing.T) {
	before := time.Now().Add(-15 * time.Minute).UnixMilli()
	since := historyWindowStart(Options{}, model.Health{}, false)
	after := time.Now().Add(-15 * time.Minute).UnixMilli()
	if since < before || since > after {
		t.Fatalf("since = %d, want %d..%d", since, before, after)
	}
}
