package command

import (
	"bytes"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestWriteLifecyclePrintsCoreClockAndKeepsExitUnknown(t *testing.T) {
	gone := int64(4102444815000)
	fakeExit := int64(424242)
	lanes := model.Lifecycle{
		SchemaVersion: 1,
		HostID:        "host-a",
		Lanes: []model.LifecycleLane{
			{
				PID:                       7,
				CreateTimeMs:              4102444800000,
				FirstObservedMs:           4102444805000,
				LastObservedMs:            4102444810000,
				State:                     "disappeared",
				DisappearanceDetectedAtMs: &gone,
				ExitTimeMs:                &fakeExit,
				Association:               "none",
			},
			{
				PID:             8,
				CreateTimeMs:    1000,
				FirstObservedMs: 1500,
				LastObservedMs:  1800,
				State:           "active",
				ExitTimeMs:      &fakeExit,
				Association:     "confirmed",
			},
		},
	}
	var plain, js, jsonl bytes.Buffer
	if err := writeLifecycle(&plain, lanes, "plain"); err != nil {
		t.Fatal(err)
	}
	if err := writeLifecycle(&js, lanes, "json"); err != nil {
		t.Fatal(err)
	}
	if err := writeLifecycle(&jsonl, lanes, "jsonl"); err != nil {
		t.Fatal(err)
	}
	text := plain.String()
	for _, want := range []string{
		"create_time_ms=4102444800000",
		"first_observed_ms=4102444805000",
		"last_observed_ms=4102444810000",
		"disappearance_detected_at_ms=4102444815000",
		"exit_time=unknown",
		"create_time_ms=1000",
		"last_observed_ms=1800",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "424242") || strings.Contains(text, "disappearance_detected_at_ms=0") {
		t.Fatalf("plain output invented a time: %s", text)
	}
	active := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "pid=8") {
			active = line
		}
	}
	if strings.Contains(active, "disappearance_detected_at_ms") {
		t.Fatalf("absent disappearance was printed: %s", active)
	}
	for _, encoded := range []string{js.String(), jsonl.String()} {
		compact := strings.ReplaceAll(encoded, " ", "")
		for _, want := range []string{
			"4102444800000",
			"4102444805000",
			"4102444810000",
			"4102444815000",
			`"exit_time_ms":null`,
		} {
			if !strings.Contains(compact, want) {
				t.Fatalf("missing %q in %s", want, encoded)
			}
		}
		if strings.Contains(encoded, "424242") {
			t.Fatalf("encoded output kept a client exit time: %s", encoded)
		}
	}
	if lanes.Lanes[0].ExitTimeMs == nil || *lanes.Lanes[0].ExitTimeMs != fakeExit {
		t.Fatal("formatter mutated the caller lane")
	}
}
