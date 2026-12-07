package analysis

import (
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestRulesCoverGrowthPressureGCAndMissingSignals(t *testing.T) {
	id := telemetry.ProcessIdentity{HostID: "host-a", PID: 7, CreateTimeMs: 1}
	q := queryAt(id, 1_000_000, 1_240_000)
	heap := int64(990)
	in := RuleInput{
		Query: q,
		Observations: []MemoryObservation{
			point(id, 1_000_000, 100, &heap),
			point(id, 1_060_000, 200, &heap),
			point(id, 1_120_000, 400, &heap),
			point(id, 1_180_000, 700, &heap),
			point(id, 1_240_000, 1_200, &heap),
		},
		HeapCommitted: []GaugePoint{{MeasuredAtMs: 1_240_000, Value: 1_000}},
		GC:            &GCActivity{Collections: 3},
		JVMSupplied:   true,
		JVMConfigs:    []string{"17|HotSpot", "17|HotSpot", "21|OpenJ9"},
		Idle:          &IdleEvidence{Idle: true},
		Churn:         &ProcessChurn{Arrivals: 2, Departures: 1},
		Host:          &HostContention{Aligned: true, HostCPUPercent: f64(95), ProcessCPUPercent: f64(60)},
	}
	got, err := EvaluateRules(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(RuleCatalog()) {
		t.Fatalf("rules=%d", len(got))
	}
	byID := map[string]Diagnostic{}
	for _, d := range got {
		byID[d.RuleID] = d
		if d.Limitations == nil || d.InvestigationHints == nil {
			t.Fatalf("%s encoded nil slices", d.RuleID)
		}
		if strings.Contains(strings.ToLower(d.Explanation), "leak") && !strings.Contains(d.Explanation, "not a leak") {
			t.Fatalf("%s states a leak: %s", d.RuleID, d.Explanation)
		}
	}
	if byID[RuleRSSGrowth].Assessment != DiagnosticDetected || byID[RuleRSSGrowth].Severity != SeverityHigh {
		t.Fatalf("rss=%+v", byID[RuleRSSGrowth].Assessment)
	}
	if byID[RuleRSSGrowthStableHeap].Assessment != DiagnosticDetected {
		t.Fatalf("stable=%s %s", byID[RuleRSSGrowthStableHeap].Assessment, byID[RuleRSSGrowthStableHeap].Explanation)
	}
	if byID[RuleIdleRetention].Assessment != DiagnosticDetected {
		t.Fatalf("idle=%s", byID[RuleIdleRetention].Assessment)
	}
	if byID[RuleHeapPressure].Assessment != DiagnosticDetected || byID[RuleHeapPressure].Severity != SeverityHigh {
		t.Fatalf("pressure=%s %s", byID[RuleHeapPressure].Assessment, byID[RuleHeapPressure].Severity)
	}
	gc := byID[RuleGCActivity]
	if gc.Assessment != DiagnosticDetected || !strings.Contains(gc.Explanation, "not pause time") {
		t.Fatalf("gc=%s %s", gc.Assessment, gc.Explanation)
	}
	if byID[RuleJVMConfigDiversity].Assessment != DiagnosticDetected {
		t.Fatalf("jvm=%s", byID[RuleJVMConfigDiversity].Assessment)
	}
	churn := byID[RuleProcessChurn]
	if churn.Assessment != DiagnosticDetected || !contains(churn.Limitations, "missed_short_lived_processes") {
		t.Fatalf("churn=%+v", churn.Limitations)
	}
	if byID[RuleCPUContention].Assessment != DiagnosticDetected {
		t.Fatalf("cpu=%s", byID[RuleCPUContention].Assessment)
	}
}

func TestRulesDoNotInventIdleHostOrChurn(t *testing.T) {
	id := telemetry.ProcessIdentity{HostID: "host-a", PID: 7, CreateTimeMs: 1}
	q := queryAt(id, 1_000_000, 1_240_000)
	in := RuleInput{Query: q, Observations: fiveRSS(id, []int64{100, 100, 100, 100, 100})}
	got, err := EvaluateRules(in)
	if err != nil {
		t.Fatal(err)
	}
	byID := index(got)
	for _, id := range []string{RuleIdleRetention, RuleProcessChurn, RuleCPUContention, RuleGCActivity, RuleJVMConfigDiversity, RuleHeapPressure} {
		if byID[id].Assessment != EvidenceInsufficient {
			t.Fatalf("%s=%s", id, byID[id].Assessment)
		}
	}
	if byID[RuleRSSGrowth].Assessment != NoDiagnostic {
		t.Fatalf("flat rss=%s %s", byID[RuleRSSGrowth].Assessment, byID[RuleRSSGrowth].Explanation)
	}
	if byID[RuleCPUContention].Explanation == "" || !contains(byID[RuleCPUContention].Limitations, "host_correlation_unavailable") {
		t.Fatalf("cpu limitations=%v", byID[RuleCPUContention].Limitations)
	}
}

func TestRulesRejectMixedIdentityAndShortSeries(t *testing.T) {
	id := telemetry.ProcessIdentity{HostID: "host-a", PID: 7, CreateTimeMs: 1}
	q := queryAt(id, 1_000_000, 1_240_000)
	rows := fiveRSS(id, []int64{10, 20, 30, 40, 50})
	rows[3].Identity.CreateTimeMs = 99
	if _, err := EvaluateRules(RuleInput{Query: q, Observations: rows}); err == nil {
		t.Fatal("pid reuse was accepted")
	}
	short := fiveRSS(id, []int64{10, 20})
	got, err := EvaluateRules(RuleInput{Query: q, Observations: short})
	if err != nil {
		t.Fatal(err)
	}
	if index(got)[RuleRSSGrowth].Assessment != EvidenceInsufficient {
		t.Fatal(index(got)[RuleRSSGrowth].Assessment)
	}
}

func TestZeroBaselineDoesNotInventAPercentage(t *testing.T) {
	id := telemetry.ProcessIdentity{HostID: "host-a", PID: 7, CreateTimeMs: 1}
	q := queryAt(id, 1_000_000, 1_240_000)
	got, err := EvaluateRules(RuleInput{Query: q, Observations: fiveRSS(id, []int64{0, 100, 200, 300, 400})})
	if err != nil {
		t.Fatal(err)
	}
	text := index(got)[RuleRSSGrowth].Explanation
	if !strings.Contains(text, "percentage omitted") {
		t.Fatal(text)
	}
}

func queryAt(id telemetry.ProcessIdentity, since, until int64) EvidenceQuery {
	return EvidenceQuery{SchemaVersion: 1, Identity: id, SinceMs: since, UntilMs: until, Limit: 100}
}

func fiveRSS(id telemetry.ProcessIdentity, values []int64) []MemoryObservation {
	out := make([]MemoryObservation, len(values))
	for i, value := range values {
		out[i] = point(id, 1_000_000+int64(i)*60_000, value, nil)
	}
	return out
}

func point(id telemetry.ProcessIdentity, at, rss int64, heap *int64) MemoryObservation {
	measured := at
	row := MemoryObservation{
		Identity: id, ObservedAtMs: at,
		RSS: Measurement{Value: &rss, MeasuredAtMs: &measured},
	}
	if heap != nil {
		row.Heap = Measurement{Value: heap, MeasuredAtMs: &measured}
	}
	return row
}

func index(rows []Diagnostic) map[string]Diagnostic {
	out := map[string]Diagnostic{}
	for _, row := range rows {
		out[row.RuleID] = row
	}
	return out
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func f64(v float64) *float64 { return &v }
