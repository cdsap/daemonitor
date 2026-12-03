package model_test

import (
	"encoding/json"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestSnapshotTelemetryJSONContract(t *testing.T) {
	const fixture = `{
  "sampled_at_ms":123,
  "host":{
   "sampled_at_ms":123,"scope":"host",
   "memory_used_bytes":{"availability":"available","value":0,"sampled_at_ms":123,"source":"probe"},
   "memory_pressure_level":{"availability":"unsupported","value":null,"source":"probe"},
   "resource":{"scope":"linux_cgroup","memory_limit_bytes":{"availability":"available","value":4096,"sampled_at_ms":123,"source":"cgroup"}}
  },
  "processes":[{
   "pid":42,"resource_scope":"process",
   "resource":{"scope":"linux_cgroup","cpu_quota_cores":{"availability":"available","value":0.5,"sampled_at_ms":123,"source":"cgroup"},"job_process_count":{"availability":"unsupported","value":null,"source":"probe"}}
  }]
 }`
	var snapshot model.Snapshot
	if err := json.Unmarshal([]byte(fixture), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Host.Scope != telemetry.ScopeHost || snapshot.Host.MemoryUsedBytes.Value == nil || *snapshot.Host.MemoryUsedBytes.Value != 0 {
		t.Fatalf("host value or scope changed: %+v", snapshot.Host)
	}
	if len(snapshot.Processes) != 1 || snapshot.Processes[0].ResourceScope != telemetry.ScopeProcess || snapshot.Processes[0].Resource.CPUQuotaCores.Value == nil || *snapshot.Processes[0].Resource.CPUQuotaCores.Value != 0.5 {
		t.Fatalf("process resource changed: %+v", snapshot.Processes)
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	// The full snapshot includes other fields; compare the fixture's fields
	// recursively so the persisted wire names, nulls, and units stay pinned.
	var want, got map[string]any
	if err := json.Unmarshal([]byte(fixture), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	assertJSONFields(t, "snapshot", got, want)
}

func assertJSONFields(t *testing.T, path string, got, want any) {
	t.Helper()
	switch expected := want.(type) {
	case map[string]any:
		actual, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("%s: expected object, got %#v", path, got)
		}
		for key, value := range expected {
			field, exists := actual[key]
			if !exists {
				t.Fatalf("%s: missing field %s", path, key)
			}
			assertJSONFields(t, path+"."+key, field, value)
		}
	case []any:
		actual, ok := got.([]any)
		if !ok || len(actual) != len(expected) {
			t.Fatalf("%s: array changed: %#v", path, got)
		}
		for i, value := range expected {
			assertJSONFields(t, path+"[]", actual[i], value)
		}
	default:
		if got != want {
			t.Fatalf("%s: got %#v, want %#v", path, got, want)
		}
	}
}
