// Package distribution enforces the same read-only channel contract as the desktop CapabilityPolicy.
package distribution

import (
	"errors"

	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
)

const UnavailableReason = "app_store_read_only"

var ErrUnavailable = errors.New(UnavailableReason)

// Restricted is determined exclusively by embedded release metadata.
func Restricted() bool { return buildinfo.Distribution == "APP_STORE" }
