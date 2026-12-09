package api

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/poll"
)

func TestUseHealthHostIDReplacesTheHostnameOnly(t *testing.T) {
	collector := poll.NewCollector()
	t.Cleanup(collector.Close)
	if collector.HostID != platform.LocalHostID() {
		t.Fatalf("collector host = %q, hostname = %q", collector.HostID, platform.LocalHostID())
	}
	useHealthHostID(collector, "health-hash")
	if collector.HostID != "health-hash" {
		t.Fatalf("collector host = %q", collector.HostID)
	}

	explicit := poll.NewCollector()
	t.Cleanup(explicit.Close)
	explicit.HostID = "host-a"
	useHealthHostID(explicit, "health-hash")
	if explicit.HostID != "host-a" {
		t.Fatalf("explicit host changed to %q", explicit.HostID)
	}
	useHealthHostID(nil, "health-hash")
}
