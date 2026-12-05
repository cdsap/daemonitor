package analysis

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

const (
	EvidenceSchemaVersion   = 1
	MaxEvidenceSamples      = 5000
	MaxEvidenceWindowMs     = 30 * 60 * 1000
	minimumEvidenceSpanMs   = 2 * 60 * 1000
	maximumEvidenceGapMs    = 2 * 60 * 1000
	minimumRSSMeasurements  = 5
	minimumHeapMeasurements = 4
)

// EvidenceQuery is the bounded, single-incarnation diagnostics query contract.
// It does not register an HTTP endpoint or change existing history queries.
type EvidenceQuery struct {
	SchemaVersion int                       `json:"schema_version"`
	Identity      telemetry.ProcessIdentity `json:"identity"`
	SinceMs       int64                     `json:"since_ms"`
	UntilMs       int64                     `json:"until_ms"`
	Limit         int                       `json:"limit"`
}

func completeIdentity(id telemetry.ProcessIdentity) bool {
	return strings.TrimSpace(id.HostID) != "" && id.PID > 0 && id.CreateTimeMs > 0
}

func (q EvidenceQuery) Validate() error {
	if q.SchemaVersion != EvidenceSchemaVersion {
		return fmt.Errorf("unsupported diagnostics schema version")
	}
	if !completeIdentity(q.Identity) {
		return fmt.Errorf("diagnostics requires host_id, pid and create_time_ms")
	}
	if q.SinceMs <= 0 || q.UntilMs <= q.SinceMs || q.UntilMs-q.SinceMs > MaxEvidenceWindowMs {
		return fmt.Errorf("diagnostics window must be positive and at most %d ms", MaxEvidenceWindowMs)
	}
	if q.Limit < 1 || q.Limit > MaxEvidenceSamples {
		return fmt.Errorf("diagnostics limit must be between 1 and %d", MaxEvidenceSamples)
	}
	return nil
}

// Measurement separates acquisition completion from observation and ingestion.
// Missing or legacy acquisition time stays nil, even when a value is present.
type Measurement struct {
	Value        *int64 `json:"value"`
	MeasuredAtMs *int64 `json:"measured_at_ms"`
}

// MemoryObservation must carry the host identity from its source. The legacy
// model.Process history projection loses host_id and must not be blindly stamped
// with the current host when preparing historical evidence.
type MemoryObservation struct {
	Identity     telemetry.ProcessIdentity `json:"identity"`
	ObservedAtMs int64                     `json:"observed_at_ms"`
	IngestedAtMs *int64                    `json:"ingested_at_ms"`
	RSS          Measurement               `json:"rss"`
	Heap         Measurement               `json:"heap"`
}

// Coverage counts acquisitions, not polling rows. Sufficient means the sampling
// policy passed; it is evidence quality, never a probability of a diagnosis.
type Coverage struct {
	ObservationCount int      `json:"observation_count"`
	MeasurementCount int      `json:"measurement_count"`
	CachedCount      int      `json:"cached_count"`
	MissingCount     int      `json:"missing_count"`
	InvalidCount     int      `json:"invalid_count"`
	ElapsedMs        int64    `json:"elapsed_ms"`
	MaxGapMs         int64    `json:"max_gap_ms"`
	Sufficient       bool     `json:"sufficient"`
	Limitations      []string `json:"limitations"`
}

// SeriesEvidence summarizes a gauge in MiB. Endpoints and rates remain null
// until coverage passes. A decrease (for example GC) is not a counter reset.
type SeriesEvidence struct {
	Unit              string   `json:"unit"`
	RateUnit          string   `json:"rate_unit"`
	FirstMeasuredAtMs *int64   `json:"first_measured_at_ms"`
	LastMeasuredAtMs  *int64   `json:"last_measured_at_ms"`
	FirstValue        *int64   `json:"first_value"`
	LastValue         *int64   `json:"last_value"`
	Change            *int64   `json:"change"`
	ChangePerHour     *float64 `json:"change_per_hour"`
	Coverage          Coverage `json:"coverage"`
}

type MemoryEvidence struct {
	SchemaVersion int                       `json:"schema_version"`
	Identity      telemetry.ProcessIdentity `json:"identity"`
	SinceMs       int64                     `json:"since_ms"`
	UntilMs       int64                     `json:"until_ms"`
	RSS           SeriesEvidence            `json:"rss"`
	Heap          SeriesEvidence            `json:"heap"`
}

// PrepareMemoryEvidence normalizes a bounded input without evaluating a rule.
// Reject oversized input rather than silently truncating or mixing incarnations.
func PrepareMemoryEvidence(q EvidenceQuery, observations []MemoryObservation) (MemoryEvidence, error) {
	if err := q.Validate(); err != nil {
		return MemoryEvidence{}, err
	}
	if len(observations) > q.Limit {
		return MemoryEvidence{}, fmt.Errorf("diagnostics input exceeds query limit")
	}
	rows := make([]MemoryObservation, 0, len(observations))
	for _, row := range observations {
		if !completeIdentity(row.Identity) {
			return MemoryEvidence{}, fmt.Errorf("observation has incomplete process identity")
		}
		if row.Identity != q.Identity {
			return MemoryEvidence{}, fmt.Errorf("observation belongs to another process incarnation")
		}
		if row.ObservedAtMs >= q.SinceMs && row.ObservedAtMs <= q.UntilMs {
			rows = append(rows, row)
		}
	}
	slices.SortStableFunc(rows, func(a, b MemoryObservation) int { return cmp.Compare(a.ObservedAtMs, b.ObservedAtMs) })
	return MemoryEvidence{
		SchemaVersion: EvidenceSchemaVersion, Identity: q.Identity, SinceMs: q.SinceMs, UntilMs: q.UntilMs,
		RSS:  summarizeSeries(q, rows, func(r MemoryObservation) Measurement { return r.RSS }, minimumRSSMeasurements),
		Heap: summarizeSeries(q, rows, func(r MemoryObservation) Measurement { return r.Heap }, minimumHeapMeasurements),
	}, nil
}

func summarizeSeries(q EvidenceQuery, rows []MemoryObservation, read func(MemoryObservation) Measurement, minimum int) SeriesEvidence {
	out := SeriesEvidence{Unit: "MiB", RateUnit: "MiB/h", Coverage: Coverage{ObservationCount: len(rows), Limitations: []string{}}}
	c := &out.Coverage
	if len(rows) > 0 {
		c.MaxGapMs = max(rows[0].ObservedAtMs-q.SinceMs, q.UntilMs-rows[len(rows)-1].ObservedAtMs)
	} else {
		c.MaxGapMs = q.UntilMs - q.SinceMs
	}
	var first, last, firstValue, lastValue int64
	var previousObservation int64
	for _, row := range rows {
		if previousObservation > 0 {
			c.MaxGapMs = max(c.MaxGapMs, row.ObservedAtMs-previousObservation)
		}
		previousObservation = row.ObservedAtMs
		m := read(row)
		if m.Value == nil || m.MeasuredAtMs == nil {
			c.MissingCount++
			continue
		}
		at, value := *m.MeasuredAtMs, *m.Value
		if value < 0 || at < q.Identity.CreateTimeMs || at < q.SinceMs || at > row.ObservedAtMs ||
			(row.IngestedAtMs != nil && *row.IngestedAtMs < row.ObservedAtMs) {
			c.InvalidCount++
			continue
		}
		// A backwards acquisition clock or overlapping source epochs cannot be used
		// to establish elapsed time. Do not reorder away this reset boundary.
		if last > 0 && at < last {
			c.InvalidCount++
			continue
		}
		if c.MeasurementCount > 0 && at == last {
			if lastValue != value {
				c.InvalidCount++
			} else {
				c.CachedCount++
			}
			continue
		}
		if c.MeasurementCount == 0 {
			first, firstValue = at, value
		} else {
			c.MaxGapMs = max(c.MaxGapMs, at-last)
		}
		last, lastValue = at, value
		c.MeasurementCount++
	}
	if c.MeasurementCount > 0 {
		out.FirstMeasuredAtMs, out.LastMeasuredAtMs = &first, &last
		c.ElapsedMs = last - first
		// Bound freshness at both edges, including a long final run of cached rows.
		c.MaxGapMs = max(c.MaxGapMs, first-q.SinceMs, q.UntilMs-last)
	}
	if c.MeasurementCount < minimum {
		c.Limitations = append(c.Limitations, "too_few_measurements")
	}
	if c.ElapsedMs < minimumEvidenceSpanMs {
		c.Limitations = append(c.Limitations, "short_measurement_window")
	}
	if c.MaxGapMs > maximumEvidenceGapMs {
		c.Limitations = append(c.Limitations, "observation_gap")
	}
	if c.InvalidCount > 0 {
		c.Limitations = append(c.Limitations, "invalid_measurements")
	}
	c.Sufficient = len(c.Limitations) == 0
	if c.Sufficient {
		change := lastValue - firstValue
		rate := float64(change) * 3_600_000 / float64(c.ElapsedMs)
		out.FirstValue, out.LastValue, out.Change, out.ChangePerHour = &firstValue, &lastValue, &change, &rate
	}
	return out
}
