package analysis

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func evidenceInt(v int64) *int64 { return &v }

func evidenceFixture() (EvidenceQuery, []MemoryObservation) {
	q := EvidenceQuery{SchemaVersion: 1, Identity: telemetry.ProcessIdentity{HostID: "host-a", PID: 7, CreateTimeMs: 1}, SinceMs: 10_000, UntilMs: 190_000, Limit: 100}
	var rows []MemoryObservation
	// Irregular acquisitions span 180 seconds, not four configured intervals.
	for i, at := range []int64{10_000, 40_000, 70_000, 130_000, 190_000} {
		m := Measurement{Value: evidenceInt(int64(100 + i*100)), MeasuredAtMs: evidenceInt(at)}
		rows = append(rows, MemoryObservation{Identity: q.Identity, ObservedAtMs: at, RSS: m, Heap: m})
	}
	return q, rows
}

func TestEvidenceUsesDistinctAcquisitionsAndActualElapsedTime(t *testing.T) {
	q, rows := evidenceFixture()
	cached := rows[0]
	cached.ObservedAtMs = 20_000
	rows = append(rows, cached)
	// A fresh equal value still counts as an acquisition.
	rows[1].Heap.Value = evidenceInt(100)
	got, err := PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	c := got.Heap.Coverage
	if !c.Sufficient || c.MeasurementCount != 5 || c.ObservationCount != 6 || c.CachedCount != 1 || c.ElapsedMs != 180_000 || c.MaxGapMs != 60_000 {
		t.Fatalf("coverage=%+v", c)
	}
	if got.Heap.ChangePerHour == nil || math.Abs(*got.Heap.ChangePerHour-8000) > 0.001 {
		t.Fatalf("heap=%+v", got.Heap)
	}
	// Caller ordering is untouched by normalization.
	if rows[len(rows)-1].ObservedAtMs != 20_000 {
		t.Fatal("mutated caller slice")
	}
}

func TestEvidenceHeapWindowIndependentOfRSS(t *testing.T) {
	q, rows := evidenceFixture()
	rows[0].Heap = Measurement{}
	got, err := PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Heap.Coverage.Sufficient || got.Heap.Coverage.MeasurementCount != 4 || got.Heap.Coverage.ElapsedMs != 150_000 || *got.Heap.ChangePerHour != 7200 || *got.RSS.ChangePerHour != 8000 {
		t.Fatalf("evidence=%+v", got)
	}
}

func TestEvidenceSamplingBoundaries(t *testing.T) {
	cases := []struct {
		name       string
		change     func(*EvidenceQuery, []MemoryObservation) []MemoryObservation
		sufficient bool
		count      int
	}{
		{"cached repeats", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			for i := range r {
				r[i].Heap = r[0].Heap
			}
			return r
		}, false, 1},
		{"unknown acquisition", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			for i := range r {
				r[i].Heap.MeasuredAtMs = nil
			}
			return r
		}, false, 0},
		{"missing metric", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			for i := range r {
				r[i].Heap.Value = nil
			}
			return r
		}, false, 0},
		{"short series", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation { return r[:3] }, false, 3},
		{"large observation gap", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			r[4].ObservedAtMs = 400_000
			r[4].Heap.MeasuredAtMs = evidenceInt(400_000)
			q.UntilMs = 400_000
			return r
		}, false, 5},
		{"stale tail", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation { q.UntilMs = 400_000; return r }, false, 5},
		{"stale head", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			for i := range r {
				r[i].ObservedAtMs += 130_000
				r[i].Heap.MeasuredAtMs = evidenceInt(r[i].ObservedAtMs)
			}
			q.UntilMs += 130_000
			return r
		}, false, 5},
		{"clock reset", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			r[3].Heap.MeasuredAtMs = evidenceInt(60_000)
			return r
		}, false, 4},
		{"conflicting cached acquisition", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			r[3].Heap.MeasuredAtMs = r[2].Heap.MeasuredAtMs
			return r
		}, false, 4},
		{"future acquisition", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			r[3].Heap.MeasuredAtMs = evidenceInt(140_000)
			return r
		}, false, 4},
		{"invalid ingestion clock", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			r[3].IngestedAtMs = evidenceInt(1)
			return r
		}, false, 4},
		{"gauge decrease is not reset", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			r[3].Heap.Value = evidenceInt(0)
			return r
		}, true, 5},
		{"zero is measured", func(q *EvidenceQuery, r []MemoryObservation) []MemoryObservation {
			for i := range r {
				r[i].Heap.Value = evidenceInt(0)
			}
			return r
		}, true, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, rows := evidenceFixture()
			rows = tc.change(&q, rows)
			got, err := PrepareMemoryEvidence(q, rows)
			if err != nil {
				t.Fatal(err)
			}
			if got.Heap.Coverage.Sufficient != tc.sufficient || got.Heap.Coverage.MeasurementCount != tc.count {
				t.Fatalf("coverage=%+v", got.Heap.Coverage)
			}
			if !tc.sufficient && (got.Heap.Change != nil || got.Heap.ChangePerHour != nil || got.Heap.FirstValue != nil || got.Heap.LastValue != nil) {
				t.Fatalf("insufficient series fabricated metrics: %+v", got.Heap)
			}
		})
	}
}

func TestEvidenceQueryBoundsAndIdentity(t *testing.T) {
	for _, change := range []func(*EvidenceQuery){
		func(q *EvidenceQuery) { q.SchemaVersion = 2 },
		func(q *EvidenceQuery) { q.Identity.HostID = " " },
		func(q *EvidenceQuery) { q.Identity.CreateTimeMs = 0 },
		func(q *EvidenceQuery) { q.Identity.PID = 0 },
		func(q *EvidenceQuery) { q.SinceMs = 0 },
		func(q *EvidenceQuery) { q.UntilMs = q.SinceMs },
		func(q *EvidenceQuery) { q.UntilMs = q.SinceMs + MaxEvidenceWindowMs + 1 },
		func(q *EvidenceQuery) { q.Limit = 0 },
		func(q *EvidenceQuery) { q.Limit = MaxEvidenceSamples + 1 },
	} {
		q, _ := evidenceFixture()
		change(&q)
		if _, err := PrepareMemoryEvidence(q, nil); err == nil {
			t.Fatalf("accepted query=%+v", q)
		}
	}
	q, rows := evidenceFixture()
	q.Limit = len(rows) - 1
	if _, err := PrepareMemoryEvidence(q, rows); err == nil {
		t.Fatal("silently truncated oversized input")
	}
	q.Limit = MaxEvidenceSamples
	q.UntilMs = q.SinceMs + MaxEvidenceWindowMs
	if err := q.Validate(); err != nil {
		t.Fatalf("rejected inclusive bounds: %v", err)
	}
	for _, id := range []telemetry.ProcessIdentity{
		{HostID: "host-a", PID: 7, CreateTimeMs: 2}, // PID reuse
		{HostID: "host-b", PID: 7, CreateTimeMs: 1}, // another host
		{PID: 7, CreateTimeMs: 1},                   // legacy identity
		{HostID: "host-a", PID: 8, CreateTimeMs: 1},
	} {
		q, rows := evidenceFixture()
		rows[0].Identity = id
		if _, err := PrepareMemoryEvidence(q, rows); err == nil {
			t.Fatalf("mixed identity=%+v", id)
		}
	}
}

func TestEvidenceJSONPreservesAbsenceAndAssessment(t *testing.T) {
	q, _ := evidenceFixture()
	e, err := PrepareMemoryEvidence(q, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := Diagnostic{SchemaVersion: 1, RuleID: "memory-growth", RuleVersion: 1, Identity: q.Identity, Scope: telemetry.ScopeProcess, SinceMs: q.SinceMs, UntilMs: q.UntilMs, Assessment: EvidenceInsufficient, Severity: SeverityNone, Evidence: e, Explanation: "Not enough distinct measurements.", Limitations: []string{"too_few_measurements"}, InvestigationHints: []string{"Collect a longer observation window."}}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"assessment":"INSUFFICIENT_DATA"`, `"first_value":null`, `"change_per_hour":null`, `"first_measured_at_ms":null`, `"measurement_count":0`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("missing %s: %s", want, b)
		}
	}
	var decoded Diagnostic
	if err := json.Unmarshal(b, &decoded); err != nil || decoded.Identity != q.Identity || decoded.Evidence.Heap.Change != nil {
		t.Fatalf("roundtrip=%+v err=%v", decoded, err)
	}
	_, rows := evidenceFixture()
	d.Evidence, err = PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	d.Assessment = NoDiagnostic
	d.Explanation = "The evaluated rule did not trigger."
	d.Limitations = []string{}
	b, err = json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"assessment":"NO_DIAGNOSTIC"`) {
		t.Fatalf("lost no-diagnostic assessment: %s", b)
	}
	// Additive fields are ignored by a schema-1 reader.
	b = []byte(strings.TrimSuffix(string(b), "}") + `,"future_field":true}`)
	if err := json.Unmarshal(b, &decoded); err != nil || decoded.Assessment != NoDiagnostic {
		t.Fatalf("additive decoding=%+v err=%v", decoded, err)
	}
}

func TestEvidenceBoundsObservationHeadEvenWithOldAcquisitions(t *testing.T) {
	q, rows := evidenceFixture()
	for i := range rows {
		rows[i].ObservedAtMs = q.UntilMs
	}
	got, err := PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got.Heap.Coverage.Sufficient || got.Heap.Coverage.MaxGapMs != 180_000 {
		t.Fatalf("covered unobserved head: %+v", got.Heap.Coverage)
	}
}

func TestEvidenceGapBoundaryAndNegativeGauge(t *testing.T) {
	q, rows := evidenceFixture()
	// Four heap acquisitions, with exactly a two-minute interval, are sufficient.
	for i, at := range []int64{10_000, 40_000, 70_000, 190_000} {
		rows[i].ObservedAtMs = at
		rows[i].Heap.MeasuredAtMs = evidenceInt(at)
	}
	rows = rows[:4]
	got, err := PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Heap.Coverage.Sufficient || got.RSS.Coverage.Sufficient || got.Heap.Coverage.MaxGapMs != 120_000 {
		t.Fatalf("boundary evidence=%+v", got)
	}
	rows[3].Heap.Value = evidenceInt(-1)
	got, err = PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got.Heap.Coverage.InvalidCount != 1 || got.Heap.Coverage.Sufficient {
		t.Fatalf("negative gauge=%+v", got.Heap)
	}
}

func TestEvidenceRejectsReturnToOlderCachedAcquisition(t *testing.T) {
	q, rows := evidenceFixture()
	rows[3].Heap = rows[0].Heap
	got, err := PrepareMemoryEvidence(q, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got.Heap.Coverage.Sufficient || got.Heap.Coverage.InvalidCount != 1 {
		t.Fatalf("clock reset=%+v", got.Heap)
	}
}
