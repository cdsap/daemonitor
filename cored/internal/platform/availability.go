package platform

import "github.com/cdsap/daemonitor/cored/internal/telemetry"

type Availability = telemetry.Availability

const (
	Available        = telemetry.Available
	Unsupported      = telemetry.Unsupported
	PermissionDenied = telemetry.PermissionDenied
	ToolUnavailable  = telemetry.ToolUnavailable
	ProbeFailed      = telemetry.ProbeFailed
	Timeout          = telemetry.Timeout
	Stale            = telemetry.Stale
	NotCollected     = telemetry.NotCollected
)
