package tui

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestTimelineViewRetainsIdentityAndAmbiguity(t *testing.T) {
	m := NewModel(Config{})
	m.width = 150
	m.height = 30
	m.timelineOpen = true
	m.timeline = model.Timeline{Lanes: []model.ProcessLane{{InstanceID: "host:42:10", CreateTimeMs: 10, FirstObservedMs: 100, LastObservedMs: 200, State: "active", Relationships: []model.TimelineRelationship{{SessionID: "a", Association: "ambiguous"}, {SessionID: "b", Association: "ambiguous"}}}}}
	view := m.renderTimeline()
	for _, want := range []string{"host:42:10", "OS created 10", "first observed 100", "last observed 200", "intervals unknown", "session a · ambiguous", "session b · ambiguous"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q: %s", want, view)
		}
	}
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if updated.(Model).timelineOpen {
		t.Fatal("esc did not leave timeline")
	}
}

func TestTimelineTUIFiltersReachCommonContract(t *testing.T) {
	c := client.New("forwarded")
	c.HTTP = &http.Client{Transport: timelineTransport(func(r *http.Request) (*http.Response, error) {
		v := r.URL.Query()
		for k, want := range map[string]string{"host_id": "selected", "role": "XCODE_BUILD", "ecosystem": "xcode", "session_id": "s", "instance_id": "selected:42:10", "since_ms": "9400000", "until_ms": "10000000", "limit": "25"} {
			if v.Get(k) != want {
				t.Fatalf("%s=%q want %q", k, v.Get(k), want)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"schema_version":1,"lanes":[]}`)), Header: make(http.Header)}, nil
	})}
	m := NewModel(Config{Client: c, Now: func() time.Time { return time.UnixMilli(10000000) }, TimelineWindow: 10 * time.Minute, TimelineFilters: model.TimelineQuery{HostID: "selected", Role: "XCODE_BUILD", Ecosystem: "xcode", SessionID: "s", InstanceID: "selected:42:10", Limit: 25}})
	msg := m.fetchTimeline()().(timelineLoadedMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
}

type timelineTransport func(*http.Request) (*http.Response, error)

func (f timelineTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
