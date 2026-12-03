package telemetry_test

import (
	"encoding/json"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestAvailabilityValid(t *testing.T) {
	valid := []telemetry.Availability{
		telemetry.Available, telemetry.Unsupported, telemetry.PermissionDenied,
		telemetry.ToolUnavailable, telemetry.ProbeFailed, telemetry.Timeout,
		telemetry.Stale, telemetry.NotCollected,
	}
	for _, a := range valid {
		if !a.Valid() {
			t.Fatalf("%q should be valid", a)
		}
	}
	if telemetry.Availability("zero").Valid() {
		t.Fatal("unknown availability must be invalid")
	}
}

func TestUnavailableMetricsSerializeAsNull(t *testing.T) {
	m := telemetry.IntUnavailable(telemetry.Unsupported, "test")
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["availability"] != string(telemetry.Unsupported) {
		t.Fatalf("availability=%v", decoded["availability"])
	}
	if decoded["value"] != nil {
		t.Fatalf("value must be null, got %#v", decoded["value"])
	}
}

func TestAvailableIntKeepsValue(t *testing.T) {
	m := telemetry.IntAvailable(42, 100, "test")
	if m.Value == nil || *m.Value != 42 || m.Availability != telemetry.Available {
		t.Fatalf("%+v", m)
	}
}

func TestMetricJSONContracts(t *testing.T) {
	tests := []struct {
		name   string
		metric any
		want   string
	}{
		{"integer zero", telemetry.IntAvailable(0, 123, "probe"), `{"availability":"available","value":0,"sampled_at_ms":123,"source":"probe"}`},
		{"real zero", telemetry.RealAvailable(0, 123, "probe"), `{"availability":"available","value":0,"sampled_at_ms":123,"source":"probe"}`},
		{"string", telemetry.StringAvailable("normal", 123, "probe"), `{"availability":"available","value":"normal","sampled_at_ms":123,"source":"probe"}`},
		{"integer null", telemetry.IntUnavailable(telemetry.Unsupported, "probe"), `{"availability":"unsupported","value":null,"source":"probe"}`},
		{"real null", telemetry.RealUnavailable(telemetry.PermissionDenied, "probe"), `{"availability":"permission_denied","value":null,"source":"probe"}`},
		{"string null", telemetry.StringUnavailable(telemetry.ProbeFailed, "probe"), `{"availability":"probe_failed","value":null,"source":"probe"}`},
		{"empty availability", telemetry.IntUnavailable("", ""), `{"availability":"not_collected","value":null}`},
		{"available without value", telemetry.RealUnavailable(telemetry.Available, ""), `{"availability":"not_collected","value":null}`},
		{"string without value", telemetry.StringUnavailable(telemetry.Available, ""), `{"availability":"not_collected","value":null}`},
		{"capability units", telemetry.MetricCapability{MetricName: "process.memory.resident_bytes", Availability: telemetry.Available, Unit: "bytes", Source: "probe", Platform: "linux", Description: "Resident memory"}, `{"metric_name":"process.memory.resident_bytes","availability":"available","unit":"bytes","source":"probe","platform":"linux","description":"Resident memory"}`},
		{"identity", telemetry.ProcessIdentity{PID: 42, CreateTimeMs: 100}, `{"pid":42,"create_time_ms":100}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.metric)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("JSON=%s, want %s", got, tt.want)
			}
		})
	}
}
