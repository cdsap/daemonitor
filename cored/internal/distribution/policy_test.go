package distribution_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/bootstrap"
	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/command"
	"github.com/cdsap/daemonitor/cored/internal/distribution"
	"github.com/cdsap/daemonitor/cored/internal/heap"
	"github.com/cdsap/daemonitor/cored/internal/remote"
	"github.com/cdsap/daemonitor/cored/internal/tui"
)

func TestStoreBackendEntryPointsRejectBeforeSideEffects(t *testing.T) {
	previous := buildinfo.Distribution
	buildinfo.Distribution = "APP_STORE"
	t.Cleanup(func() { buildinfo.Distribution = previous })
	ctx := context.Background()
	prober := heap.NewProber()
	prober.LookPath = func(string) (string, error) { t.Fatal("must not look up external tools"); return "", nil }
	prober.Runner = func(context.Context, string, ...string) (string, error) {
		t.Fatal("must not execute tools")
		return "", nil
	}
	_, err := prober.SampleFor(ctx, 123, 456)
	if heap.FailureCategory(err) != distribution.UnavailableReason {
		t.Fatalf("sample: %v", err)
	}
	_, err = prober.GCFor(ctx, 123, 456)
	if heap.FailureCategory(err) != distribution.UnavailableReason {
		t.Fatalf("GC: %v", err)
	}
	for _, advanced := range []bool{false, true} {
		_, err = prober.ProbeFamily(ctx, 123, 456, advanced)
		if heap.FailureCategory(err) != distribution.UnavailableReason {
			t.Fatalf("family: %v", err)
		}
	}
	if flags := prober.FlagsFor(ctx, 123, 456); flags.Reason != distribution.UnavailableReason || len(flags.Flags) != 0 {
		t.Fatalf("flags: %+v", flags)
	}
	if err = tui.TerminateProcess(ctx, -1, 0); !errors.Is(err, distribution.ErrUnavailable) {
		t.Fatalf("terminate: %v", err)
	}
	if _, err = remote.DialSSH(ctx, "invalid alias"); !errors.Is(err, distribution.ErrUnavailable) {
		t.Fatalf("SSH: %v", err)
	}
	if err = bootstrap.StartCored("must-not-execute", "unused", "unused"); !errors.Is(err, distribution.ErrUnavailable) {
		t.Fatalf("relaunch: %v", err)
	}
	opts, err := command.ParseArgs([]string{"observe", "--", "must-not-execute"})
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := command.Run(ctx, opts, &stdout, &stderr); code != 2 || stderr.String() != distribution.UnavailableReason+"\n" {
		t.Fatalf("observe: code=%d stderr=%q", code, stderr.String())
	}
}

func TestChannelContract(t *testing.T) {
	previous := buildinfo.Distribution
	t.Cleanup(func() { buildinfo.Distribution = previous })
	for _, channel := range []string{"DIRECT", "APP_STORE"} {
		buildinfo.Distribution = channel
		if distribution.Restricted() != (channel == "APP_STORE") {
			t.Fatal(channel)
		}
	}
}
