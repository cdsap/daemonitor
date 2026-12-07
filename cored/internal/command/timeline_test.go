package command

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestTimelineFlagsAndOutput(t *testing.T) {
	opts, err := ParseArgs([]string{"timeline", "--host-id", "h", "--instance-id", "h:42:10", "--session-id", "s", "--role", "GRADLE_DAEMON", "--ecosystem", "gradle", "--since", "15m", "--json"})
	if err != nil || opts.HostID != "h" || opts.InstanceID != "h:42:10" || opts.SessionID != "s" || opts.Role != "GRADLE_DAEMON" {
		t.Fatalf("%+v %v", opts, err)
	}
	result := model.Timeline{SchemaVersion: 1, Query: model.TimelineQuery{HostID: "h", SinceMs: 50, UntilMs: 200}, Limitations: []string{"intervals_between_observations_unknown"}, Lanes: []model.ProcessLane{{InstanceID: "h:42:10", HostID: "h", PID: 42, CreateTimeMs: 10, FirstObservedMs: 100, LastObservedMs: 120, State: "active", Relationships: []model.TimelineRelationship{{SessionID: "s", Association: "ambiguous"}}, Events: []model.ProcessEvent{{TimestampMs: 100, EventType: "process.first_observed"}}}}}
	for _, format := range []string{"json", "jsonl", "plain", "csv"} {
		var buf bytes.Buffer
		if err := writeTimeline(&buf, result, format); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"h:42:10", "ambiguous", "100", "120", "process.first_observed"} {
			if !strings.Contains(buf.String(), want) {
				t.Fatalf("%s missing %s: %s", format, want, buf.String())
			}
		}
		if format == "jsonl" {
			var decoded model.Timeline
			if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &decoded); err != nil || decoded.Query.SinceMs != 50 || len(decoded.Limitations) != 1 {
				t.Fatalf("lost envelope: %s", buf.String())
			}
		}
	}
}
