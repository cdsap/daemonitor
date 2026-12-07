package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/poll"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestTimelineHTTPContract(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "timeline.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.ObserveProcesses("host", 100, []model.Process{{PID: 42, StartTimeMs: 10, Type: "GRADLE_DAEMON", CommandLine: "secret-command"}}); err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st}
	base := "/v1/processes/timeline?schema_version=1&host_id=host&since_ms=50&until_ms=200&limit=10"
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", base, 200},
		{"POST", base, 405},
		{"GET", base + "&pid=42", 400},
		{"GET", base + "&host_id=other", 400},
		{"GET", base + "&role=", 400},
		{"GET", base + "&bad;x=1", 400},
		{"GET", strings.Replace(base, "schema_version=1", "schema_version=2", 1), 400},
		{"GET", strings.Replace(base, "limit=10", "limit=1", 1), 422},
		{"GET", strings.Replace(base, "limit=10", "limit=5001", 1), 400},
		{"GET", strings.Replace(base, "host_id=host", "host_id=missing", 1), 200},
		{"GET", strings.Replace(base, "since_ms=50", "since_ms=-1", 1), 400},
		{"GET", strings.Replace(base, "until_ms=200", "until_ms=1", 1), 400},
		{"GET", strings.Replace(base, "until_ms=200", "until_ms=604800051", 1), 400},
	} {
		w := httptest.NewRecorder()
		s.handleTimeline(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s %s => %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "secret-command") {
			t.Fatal("private metadata leaked")
		}
		if w.Code == 200 {
			var result model.Timeline
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.SchemaVersion != 1 || result.Lanes == nil || result.Limitations == nil {
				t.Fatalf("invalid envelope: %+v", result)
			}
		}
	}
}

// Both connection types exercise the real endpoint and native client projection.
// Desktop parses this same fixture in GoCoreTimelineTest.
func TestTimelineNativeAndDesktopSharedEvidence(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "shared.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, row := range []struct{ at, start int64 }{{100, 10}, {200, 150}} {
		if err := st.ObserveProcesses("host", row.at, []model.Process{{PID: 42, StartTimeMs: row.start, Type: "GRADLE_DAEMON"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b"} {
		session := sessions.BuildSession{BuildSessionOpenRequest: sessions.BuildSessionOpenRequest{SessionID: id, HostID: "host"}}
		summary := sessions.BuildSessionSummary{SessionID: id, Ecosystem: "gradle", StartedAtMs: 50, EndedAtMs: 250, Processes: []sessions.BuildSessionProcessSummary{{PID: 42, StartTimeMs: 10, Association: "ambiguous"}}}
		if err := st.SaveBuildSessionSummary(session, summary); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile("../../../docs/specs/fixtures/process-timeline-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var want model.Timeline
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st}
	for _, socket := range []string{"local", "forwarded"} {
		c := client.New(socket)
		c.HTTP = &http.Client{Transport: timelineRoundTrip(func(req *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			s.handleTimeline(w, req)
			return w.Result(), nil
		})}
		got, err := c.Timeline(context.Background(), want.Query)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s evidence differs: %+v %v", socket, got, err)
		}
	}
}

type timelineRoundTrip func(*http.Request) (*http.Response, error)

func (f timelineRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTimelineCapabilityAdvertisesOnlyAdditiveBounds(t *testing.T) {
	s := &Server{Collector: &poll.Collector{}}
	w := httptest.NewRecorder()
	s.handleCapabilities(w, httptest.NewRequest("GET", "/v1/capabilities", nil))
	var caps model.Capabilities
	if err := json.Unmarshal(w.Body.Bytes(), &caps); err != nil {
		t.Fatal(err)
	}
	if caps.SchemaVersion != 1 || caps.Timeline == nil || !reflect.DeepEqual(caps.Timeline.SchemaVersions, []int{1}) || caps.Timeline.MaxRecords != 5000 || caps.Timeline.MaxWindowMs != 604800000 {
		t.Fatalf("capabilities: %+v", caps)
	}
}
