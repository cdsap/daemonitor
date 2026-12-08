package store_test

import (
	"path/filepath"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestLifecycleSeparatesPIDReuseHostsAndSessions(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "lanes.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	host := "host-a"
	first := model.Process{PID: 42, Type: "GRADLE_DAEMON", CommandLine: "old", StartTimeMs: 1000, Status: "R"}
	reused := model.Process{PID: 42, Type: "GRADLE_DAEMON", CommandLine: "new", StartTimeMs: 5000, Status: "R"}
	if err := s.ObserveProcesses(host, 2000, []model.Process{first}); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveProcesses(host, 6000, []model.Process{reused}); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveProcesses("host-b", 2000, []model.Process{{
		PID: 42, Type: "GRADLE_DAEMON", CommandLine: "other", StartTimeMs: 1000, Status: "R",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertSnapshotForHost(host, model.Snapshot{SampledAtMs: 2000, Processes: []model.Process{first}}); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertSnapshotForHost(host, model.Snapshot{SampledAtMs: 2000 + model.LifecycleGapThresholdMs + 1, Processes: []model.Process{first}}); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"build-1", "build-2"} {
		summary := sessions.BuildSessionSummary{
			SessionID: id, StartedAtMs: 2000, EndedAtMs: 7000,
			Processes: []sessions.BuildSessionProcessSummary{{
				PID: 42, StartTimeMs: 1000, Type: "GRADLE_DAEMON", Association: sessions.AssociationConfirmed,
			}},
		}
		if err := s.SaveBuildSessionSummary(sessions.BuildSession{
			BuildSessionOpenRequest: sessions.BuildSessionOpenRequest{HostID: host},
		}, summary); err != nil {
			t.Fatal(err)
		}
	}

	lanes, err := s.LifecycleLanes(store.LifecycleFilter{HostID: host, SinceMs: 1, UntilMs: 200_000, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(lanes) != 2 {
		t.Fatalf("lanes=%d %+v", len(lanes), lanes)
	}
	if lanes[0].CreateTimeMs == lanes[1].CreateTimeMs || lanes[0].ProcessInstanceID == lanes[1].ProcessInstanceID {
		t.Fatalf("pid reuse joined lanes: %+v", lanes)
	}
	if lanes[0].CreateTimeMs != 1000 || lanes[0].FirstObservedMs != 2000 {
		t.Fatalf("os create time and first observation collapsed: %+v", lanes[0])
	}
	if lanes[0].State != "disappeared" || lanes[0].ExitTimeMs != nil || lanes[0].DisappearanceDetectedAtMs == nil {
		t.Fatalf("disappearance invented an exit: %+v", lanes[0])
	}
	if len(lanes[0].Gaps) != 1 || lanes[0].Gaps[0].State != "unknown" {
		t.Fatalf("gap=%+v", lanes[0].Gaps)
	}
	if lanes[0].Association != "ambiguous" || len(lanes[0].Sessions) != 2 {
		t.Fatalf("concurrent sessions association=%s sessions=%v", lanes[0].Association, lanes[0].Sessions)
	}
	if lanes[1].State != "active" || lanes[1].ExitTimeMs != nil {
		t.Fatalf("reused pid lane=%+v", lanes[1])
	}

	other, err := s.LifecycleLanes(store.LifecycleFilter{HostID: "host-b", SinceMs: 1, UntilMs: 10_000, Limit: 10})
	if err != nil || len(other) != 1 || other[0].HostID != "host-b" {
		t.Fatalf("other host lanes=%+v err=%v", other, err)
	}
	missed, err := s.LifecycleLanes(store.LifecycleFilter{HostID: host, SinceMs: 1, UntilMs: 200_000, Limit: 10, PID: 99})
	if err != nil || len(missed) != 0 {
		t.Fatalf("unobserved pid lanes=%+v err=%v", missed, err)
	}
}

func TestLifecycleRejectsUnboundedQuery(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "bound.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.ObserveProcesses("host", 100, []model.Process{{PID: 1, Type: "GRADLE_DAEMON", StartTimeMs: 10}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.LifecycleLanes(store.LifecycleFilter{HostID: "host", SinceMs: 1, UntilMs: 10, Limit: model.MaxLifecycleLanes + 1})
	if err == nil {
		t.Fatal("oversized limit was accepted")
	}
}
