package tui

import (
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestLifecycleDetailLinesKeepExitUnknownAndLanesSeparate(t *testing.T) {
	loading := lifecycleDetailLines(Model{detailLoading: true})
	if !strings.Contains(strings.Join(loading, "\n"), "loading") {
		t.Fatalf("loading=%v", loading)
	}
	detected := int64(200)
	exit := int64(999)
	text := strings.Join(lifecycleDetailLines(Model{
		detailLifecycleLoaded: true,
		detailLifecycle: model.Lifecycle{
			Limitations: []string{"unobserved_processes_are_omitted"},
			Lanes: []model.LifecycleLane{
				{
					ProcessInstanceID: "host-a:7:100", HostID: "host-a", PID: 7,
					CreateTimeMs: 100, FirstObservedMs: 140, LastObservedMs: 180,
					State: "disappeared", DisappearanceDetectedAtMs: &detected, ExitTimeMs: &exit,
					Association: "ambiguous", Sessions: []string{"s1", "s2"},
					Gaps:        []model.LifecycleGap{{FromMs: 150, UntilMs: 160, State: "unknown"}},
					Limitations: []string{"disappearance_is_not_exit_time"},
				},
				{
					ProcessInstanceID: "host-a:7:300", HostID: "host-a", PID: 7,
					CreateTimeMs: 300, FirstObservedMs: 300, LastObservedMs: 400,
					State: "active", Association: "confirmed",
				},
			},
		},
	}), "\n")
	for _, want := range []string{
		"unobserved_processes_are_omitted",
		"host-a:7:100",
		"host-a:7:300",
		"OS create",
		"100",
		"First observed",
		"140",
		"Exit time",
		"unknown",
		"missed poll, not an exit",
		"ambiguous",
		"150..160",
		"disappearance_is_not_exit_time",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "999") || strings.Contains(text, "exited") {
		t.Fatalf("exit was invented: %s", text)
	}
	empty := strings.Join(lifecycleDetailLines(Model{detailLifecycleLoaded: true}), "\n")
	if !strings.Contains(empty, "Unobserved processes are omitted.") {
		t.Fatalf("empty=%s", empty)
	}
}

func TestLifecycleDetailLinesKeepCoreClockTimestamps(t *testing.T) {
	gone := int64(4102444815000)
	exit := int64(424242)
	text := strings.Join(lifecycleDetailLines(Model{
		detailLifecycleLoaded: true,
		detailLifecycle: model.Lifecycle{
			Lanes: []model.LifecycleLane{{
				ProcessInstanceID:         "host-a:7:4102444800000",
				HostID:                    "host-a",
				PID:                       7,
				CreateTimeMs:              4102444800000,
				FirstObservedMs:           4102444805000,
				LastObservedMs:            4102444810000,
				State:                     "disappeared",
				DisappearanceDetectedAtMs: &gone,
				ExitTimeMs:                &exit,
				Association:               "none",
			}},
		},
	}), "\n")
	for _, want := range []string{
		"4102444800000",
		"4102444805000",
		"4102444810000",
		"4102444815000 (missed poll, not an exit)",
		"Exit time",
		"unknown",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "424242") {
		t.Fatalf("client replaced the core clock with an exit time: %s", text)
	}
}
