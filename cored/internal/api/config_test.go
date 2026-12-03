package api_test

import (
	"time"

	"github.com/cdsap/daemonitor/cored/internal/observe"
)

func testCadences(interval time.Duration) observe.Cadences {
	c := observe.DefaultCadences()
	c.ProcessOS = interval
	return c
}
