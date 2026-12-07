package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestObservationsDoNotDisappearOtherHosts(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "hosts.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := []model.Process{{PID: 42, StartTimeMs: 10, Type: "GRADLE_DAEMON"}}
	if err := s.ObserveProcesses("a", 100, p); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveProcesses("b", 200, p); err != nil {
		t.Fatal(err)
	}
	events, err := s.ListEvents(0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.EventType == store.EventDisappearanceDetected {
			t.Fatalf("other host disappeared: %+v", e)
		}
	}
}

func TestTimelineIncarnationsTimesFiltersAndBounds(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "timeline.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, row := range []struct {
		host      string
		at, start int64
	}{{"a", 100, 10}, {"b", 110, 10}, {"a", 200, 150}} {
		if err := s.ObserveProcesses(row.host, row.at, []model.Process{{PID: 42, StartTimeMs: row.start, Type: "GRADLE_DAEMON", CommandLine: "private-value"}}); err != nil {
			t.Fatal(err)
		}
	}
	q := model.TimelineQuery{SchemaVersion: 1, HostID: "a", SinceMs: 50, UntilMs: 300, Limit: 100}
	got, err := s.Timeline(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lanes) != 2 {
		t.Fatalf("lanes=%+v", got.Lanes)
	}
	a, b := got.Lanes[0], got.Lanes[1]
	if a.CreateTimeMs != 10 || a.FirstObservedMs != 100 || a.LastObservedMs != 100 || a.DisappearanceDetectedMs == nil || *a.DisappearanceDetectedMs != 200 || a.State != "disappeared" || b.State != "active" {
		t.Fatalf("incorrect observation evidence: %+v", got.Lanes)
	}
	q.InstanceID = b.InstanceID
	got, err = s.Timeline(context.Background(), q)
	if err != nil || len(got.Lanes) != 1 || got.Lanes[0].CreateTimeMs != 150 {
		t.Fatalf("instance filter: %+v %v", got, err)
	}
	q.InstanceID = ""
	q.Role = "XCODE_BUILD"
	got, err = s.Timeline(context.Background(), q)
	if err != nil || len(got.Lanes) != 0 {
		t.Fatalf("role filter: %+v %v", got, err)
	}
	q.Role = ""
	q.Ecosystem = "bazel"
	got, err = s.Timeline(context.Background(), q)
	if err != nil || len(got.Lanes) != 0 {
		t.Fatalf("ecosystem filter: %+v %v", got, err)
	}
	q.Ecosystem = ""
	q.Limit = 1
	if _, err = s.Timeline(context.Background(), q); !errors.Is(err, store.ErrTimelineLimit) {
		t.Fatalf("want overflow, got %v", err)
	}
	q.Limit = 100
	q.HostID = "b"
	got, err = s.Timeline(context.Background(), q)
	if err != nil || len(got.Lanes) != 1 || got.Lanes[0].State != "active" {
		t.Fatalf("host filter: %+v %v", got, err)
	}
	q.HostID = "missing"
	got, err = s.Timeline(context.Background(), q)
	if err != nil || got.Lanes == nil || len(got.Lanes) != 0 {
		t.Fatalf("missed processes fabricated: %+v %v", got, err)
	}
}

func TestTimelinePreservesSessionAssociations(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "sessions.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.ObserveProcesses("a", 100, []model.Process{{PID: 42, StartTimeMs: 10, Type: "KOTLIN_DAEMON"}}); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		id, host, association string
		start                 int64
	}{{"one", "a", "ambiguous", 10}, {"two", "a", "ambiguous", 10}, {"wrong-host", "b", "confirmed", 10}, {"wrong-incarnation", "a", "confirmed", 20}} {
		sess := sessions.BuildSession{BuildSessionOpenRequest: sessions.BuildSessionOpenRequest{SessionID: item.id, HostID: item.host}}
		sum := sessions.BuildSessionSummary{SessionID: item.id, Ecosystem: "gradle", StartedAtMs: 50, EndedAtMs: 200, Processes: []sessions.BuildSessionProcessSummary{{PID: 42, StartTimeMs: item.start, Association: item.association}}}
		if err := s.SaveBuildSessionSummary(sess, sum); err != nil {
			t.Fatal(err)
		}
	}
	q := model.TimelineQuery{SchemaVersion: 1, HostID: "a", SinceMs: 50, UntilMs: 300, Limit: 100, SessionID: "one"}
	got, err := s.Timeline(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lanes) != 1 || len(got.Lanes[0].Relationships) != 2 {
		t.Fatalf("relationships: %+v", got)
	}
	for _, r := range got.Lanes[0].Relationships {
		if r.Association != "ambiguous" {
			t.Fatalf("ambiguity lost: %+v", r)
		}
	}
	q.Limit = 2
	if _, err := s.Timeline(context.Background(), q); !errors.Is(err, store.ErrTimelineLimit) {
		t.Fatalf("relationship overflow: %v", err)
	}
	q.Limit = 100
	q.SessionID = "wrong-host"
	got, err = s.Timeline(context.Background(), q)
	if err != nil || len(got.Lanes) != 0 {
		t.Fatalf("cross-host session: %+v %v", got, err)
	}
}

func TestTimelineLargeHistoryBoundAndCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.sqlite")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Old unrelated history must not consume the matching-result bound.
	_, err = db.Exec(`WITH RECURSIVE seq(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM seq WHERE x<20000)
 INSERT INTO process_instances(id,host_id,pid,create_time_ms,process_type,first_observed_ms,last_observed_ms,disappeared_at_ms)
 SELECT 'current:'||x||':1','current',x,1,'XCODE_BUILD',10,20,30 FROM seq`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveProcesses("current", 100, []model.Process{{PID: 42, StartTimeMs: 10, Type: "GRADLE_DAEMON"}}); err != nil {
		t.Fatal(err)
	}
	q := model.TimelineQuery{SchemaVersion: 1, HostID: "current", SinceMs: 50, UntilMs: 200, Limit: 2, Ecosystem: "gradle"}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := s.Timeline(ctx, q)
	if err != nil || len(got.Lanes) != 1 {
		t.Fatalf("bounded history: %+v %v", got, err)
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := s.Timeline(canceled, q); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	// A long-lived lane's event history must not be silently truncated either.
	for i := int64(101); i < 110; i++ {
		p := model.Process{PID: 42, StartTimeMs: 10, Type: "GRADLE_DAEMON", CommandLine: fmt.Sprint(i)}
		if err := s.ObserveProcesses("current", i, []model.Process{p}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Timeline(context.Background(), q); !errors.Is(err, store.ErrTimelineLimit) {
		t.Fatalf("event overflow: %v", err)
	}
	q.SinceMs = 105
	q.Limit = 10
	got, err = s.Timeline(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range got.Lanes[0].Events {
		if event.TimestampMs < 105 || event.TimestampMs > 200 {
			t.Fatalf("event outside window: %+v", event)
		}
	}
}
