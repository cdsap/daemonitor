package client

import (
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

// CoreClock is the core's sample time, then its last persist time.
func CoreClock(health model.Health) int64 {
	if health.ProcessSampledAtMs > 0 {
		return health.ProcessSampledAtMs
	}
	return health.LastPersistedAtMs
}

// CoreWindow anchors a query window to the core clock. A client whose clock
// differs from the core must not move the window off the core's samples.
// A non-positive core time falls back to this process clock.
func CoreWindow(coreNowMs int64, window time.Duration) (sinceMs, untilMs int64) {
	untilMs = coreNowMs
	if untilMs <= 0 {
		untilMs = time.Now().UnixMilli()
	}
	sinceMs = untilMs - window.Milliseconds()
	if sinceMs < 0 {
		sinceMs = 0
	}
	return sinceMs, untilMs
}
