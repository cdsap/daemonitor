package analysis

import (
	"fmt"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

const (
	RuleRSSGrowth           = "rss_growth"
	RuleRSSGrowthStableHeap = "rss_growth_stable_heap"
	RuleIdleRetention       = "idle_retention"
	RuleHeapPressure        = "heap_pressure"
	RuleGCActivity          = "gc_activity"
	RuleJVMConfigDiversity  = "jvm_config_diversity"
	RuleProcessChurn        = "process_churn"
	RuleCPUContention       = "cpu_contention"

	ruleVersion          = 1
	rssGrowthMB          = 256
	rssHighGrowthMB      = 1024
	rssGrowthFraction    = 0.20
	stableHeapNoiseMB    = 32
	heapPressureRatio    = 0.90
	heapPressureHigh     = 0.98
	hostContentionCPU    = 80.0
	processContentionCPU = 50.0
)

// GaugePoint is one valid gauge acquisition. Callers omit missing values
// instead of sending zero.
type GaugePoint struct {
	MeasuredAtMs int64
	Value        int64
}

// GCActivity is a collection count over the query window. It is not pause time.
type GCActivity struct {
	Collections int64
	Reset       bool
}

// IdleEvidence is supplied only when idleness was actually observed.
type IdleEvidence struct {
	Idle bool
}

// ProcessChurn counts incarnations seen by a lifecycle query. It does not
// prove that short-lived processes were absent.
type ProcessChurn struct {
	Arrivals   int
	Departures int
}

// HostContention is usable only when process and host samples share an alignment.
type HostContention struct {
	Aligned           bool
	HostCPUPercent    *float64
	ProcessCPUPercent *float64
}

// RuleInput carries memory observations plus optional signals. A nil optional
// signal means the caller did not have that evidence; rules must not invent it.
type RuleInput struct {
	Query         EvidenceQuery
	Observations  []MemoryObservation
	HeapCommitted []GaugePoint
	GC            *GCActivity
	JVMConfigs    []string
	JVMSupplied   bool
	Idle          *IdleEvidence
	Churn         *ProcessChurn
	Host          *HostContention
}

type RuleInfo struct {
	ID      string
	Version int
}

func RuleCatalog() []RuleInfo {
	return []RuleInfo{
		{RuleRSSGrowth, ruleVersion},
		{RuleRSSGrowthStableHeap, ruleVersion},
		{RuleIdleRetention, ruleVersion},
		{RuleHeapPressure, ruleVersion},
		{RuleGCActivity, ruleVersion},
		{RuleJVMConfigDiversity, ruleVersion},
		{RuleProcessChurn, ruleVersion},
		{RuleCPUContention, ruleVersion},
	}
}

// EvaluateRules runs every catalog rule. Insufficient evidence is a result,
// not a healthy verdict and not a reason to skip the rule.
func EvaluateRules(in RuleInput) ([]Diagnostic, error) {
	evidence, err := PrepareMemoryEvidence(in.Query, in.Observations)
	if err != nil {
		return nil, err
	}
	out := make([]Diagnostic, 0, len(RuleCatalog()))
	for _, rule := range RuleCatalog() {
		out = append(out, evaluateRule(rule, in, evidence))
	}
	return out, nil
}

func evaluateRule(rule RuleInfo, in RuleInput, evidence MemoryEvidence) Diagnostic {
	switch rule.ID {
	case RuleRSSGrowth:
		return rssGrowth(in.Query, evidence)
	case RuleRSSGrowthStableHeap:
		return rssGrowthStableHeap(in.Query, evidence)
	case RuleIdleRetention:
		return idleRetention(in.Query, evidence, in.Idle)
	case RuleHeapPressure:
		return heapPressure(in.Query, evidence, in.HeapCommitted)
	case RuleGCActivity:
		return gcActivity(in.Query, evidence, in.GC)
	case RuleJVMConfigDiversity:
		return jvmDiversity(in.Query, evidence, in.JVMSupplied, in.JVMConfigs)
	case RuleProcessChurn:
		return processChurn(in.Query, evidence, in.Churn)
	case RuleCPUContention:
		return cpuContention(in.Query, evidence, in.Host)
	default:
		return insufficient(rule.ID, in.Query, evidence, "rule is not implemented", nil, nil)
	}
}

func rssGrowth(q EvidenceQuery, evidence MemoryEvidence) Diagnostic {
	series := evidence.RSS
	if !series.Coverage.Sufficient {
		return insufficient(RuleRSSGrowth, q, evidence, "RSS growth was not evaluated because the RSS series is not sufficient.", series.Coverage.Limitations, longerWindowHint())
	}
	detected, high := growing(series)
	if !detected {
		return clear(RuleRSSGrowth, q, evidence, rssClearText(series))
	}
	severity := SeverityWarning
	if high {
		severity = SeverityHigh
	}
	return detectedResult(RuleRSSGrowth, q, evidence, severity, rssDetectedText(series), nil, activityHints())
}

func rssGrowthStableHeap(q EvidenceQuery, evidence MemoryEvidence) Diagnostic {
	if !evidence.RSS.Coverage.Sufficient || !evidence.Heap.Coverage.Sufficient {
		limits := append([]string{}, evidence.RSS.Coverage.Limitations...)
		limits = append(limits, evidence.Heap.Coverage.Limitations...)
		if !evidence.Heap.Coverage.Sufficient {
			limits = append(limits, "heap_unavailable")
		}
		return insufficient(RuleRSSGrowthStableHeap, q, evidence, "RSS growth with a stable heap needs sufficient RSS and heap series.", limits, longerWindowHint())
	}
	detected, high := growing(evidence.RSS)
	stable := evidence.Heap.Change != nil && abs64(*evidence.Heap.Change) <= stableHeapNoiseMB
	if !detected || !stable {
		return clear(RuleRSSGrowthStableHeap, q, evidence, "RSS did not grow while used heap stayed within 32 MiB.")
	}
	severity := SeverityWarning
	if high {
		severity = SeverityHigh
	}
	return detectedResult(RuleRSSGrowthStableHeap, q, evidence, severity, fmt.Sprintf(
		"RSS changed by %d MiB over %d ms while used heap changed by %d MiB, inside the 32 MiB stable band. This is resident-set growth, not a leak verdict.",
		*evidence.RSS.Change, evidence.RSS.Coverage.ElapsedMs, *evidence.Heap.Change,
	), nil, activityHints())
}

func idleRetention(q EvidenceQuery, evidence MemoryEvidence, idle *IdleEvidence) Diagnostic {
	if idle == nil {
		return insufficient(RuleIdleRetention, q, evidence, "Idle retention was not evaluated because no idle evidence was supplied.", []string{"idle_evidence_unavailable"}, []string{"Do not treat the process as idle without an explicit idle observation."})
	}
	if !idle.Idle {
		return clear(RuleIdleRetention, q, evidence, "The supplied idle evidence says the process was not idle.")
	}
	if !evidence.RSS.Coverage.Sufficient || evidence.RSS.Change == nil {
		return insufficient(RuleIdleRetention, q, evidence, "Idle was observed, but RSS is not sufficient to judge retention.", append([]string{"idle_observed"}, evidence.RSS.Coverage.Limitations...), longerWindowHint())
	}
	if *evidence.RSS.Change < -stableHeapNoiseMB {
		return clear(RuleIdleRetention, q, evidence, "RSS fell by more than 32 MiB during the supplied idle interval.")
	}
	return detectedResult(RuleIdleRetention, q, evidence, SeverityWarning, fmt.Sprintf(
		"RSS changed by %d MiB over %d ms while the process was observed idle. Retention here means RSS did not fall by more than 32 MiB.",
		*evidence.RSS.Change, evidence.RSS.Coverage.ElapsedMs,
	), []string{"idle_observed"}, []string{"Compare this interval with build activity before treating retained RSS as a problem."})
}

func heapPressure(q EvidenceQuery, evidence MemoryEvidence, committed []GaugePoint) Diagnostic {
	if !evidence.Heap.Coverage.Sufficient || evidence.Heap.LastValue == nil || evidence.Heap.LastMeasuredAtMs == nil {
		return insufficient(RuleHeapPressure, q, evidence, "Heap pressure needs a sufficient used-heap series.", append([]string{}, evidence.Heap.Coverage.Limitations...), longerWindowHint())
	}
	committedValue, ok := committedAt(*evidence.Heap.LastMeasuredAtMs, committed)
	if !ok || committedValue <= 0 {
		return insufficient(RuleHeapPressure, q, evidence, "Heap pressure needs used and committed heap at the same acquisition.", []string{"heap_committed_unavailable"}, []string{"Committed heap was not stored for the last used-heap acquisition."})
	}
	ratio := float64(*evidence.Heap.LastValue) / float64(committedValue)
	if ratio < heapPressureRatio {
		return clear(RuleHeapPressure, q, evidence, fmt.Sprintf("Used heap is %.0f%% of committed heap at the last acquisition.", ratio*100))
	}
	severity := SeverityWarning
	if ratio >= heapPressureHigh {
		severity = SeverityHigh
	}
	return detectedResult(RuleHeapPressure, q, evidence, severity, fmt.Sprintf(
		"Used heap %d MiB is %.0f%% of committed heap %d MiB at %d. This is occupancy of the committed heap, not a leak verdict.",
		*evidence.Heap.LastValue, ratio*100, committedValue, *evidence.Heap.LastMeasuredAtMs,
	), nil, []string{"A manual heap profile can show what retained the used heap. This rule does not take one."})
}

func gcActivity(q EvidenceQuery, evidence MemoryEvidence, gc *GCActivity) Diagnostic {
	if gc == nil {
		return insufficient(RuleGCActivity, q, evidence, "GC activity was not evaluated because no collection counts were supplied.", []string{"gc_counts_unavailable"}, []string{"Collection counts are not pause time."})
	}
	limits := []string{"gc_pause_time_unavailable"}
	if gc.Reset {
		limits = append(limits, "gc_counter_reset")
	}
	if gc.Collections <= 0 {
		return clearWith(RuleGCActivity, q, evidence, "No garbage collections were counted in this window. The count is not pause time.", limits)
	}
	return detectedResult(RuleGCActivity, q, evidence, SeverityInfo, fmt.Sprintf(
		"%d garbage collections were counted over %d ms. This is a collection count, not pause time.",
		gc.Collections, q.UntilMs-q.SinceMs,
	), limits, []string{"Pause time is unavailable. Do not read this count as time spent in GC."})
}

func jvmDiversity(q EvidenceQuery, evidence MemoryEvidence, supplied bool, configs []string) Diagnostic {
	if !supplied {
		return insufficient(RuleJVMConfigDiversity, q, evidence, "JVM configuration diversity was not evaluated because no effective configuration was supplied.", []string{"jvm_config_unavailable"}, nil)
	}
	seen := map[string]struct{}{}
	for _, config := range configs {
		config = strings.TrimSpace(config)
		if config != "" {
			seen[config] = struct{}{}
		}
	}
	if len(seen) <= 1 {
		return clear(RuleJVMConfigDiversity, q, evidence, fmt.Sprintf("%d distinct effective JVM configuration was observed.", len(seen)))
	}
	return detectedResult(RuleJVMConfigDiversity, q, evidence, SeverityInfo, fmt.Sprintf(
		"%d distinct effective JVM configurations were observed for this incarnation. Values are not included.",
		len(seen),
	), nil, []string{"Compare JDK and JVM vendor only through the redacted configuration already stored for the process."})
}

func processChurn(q EvidenceQuery, evidence MemoryEvidence, churn *ProcessChurn) Diagnostic {
	if churn == nil {
		return insufficient(RuleProcessChurn, q, evidence, "Process churn was not evaluated because lifecycle evidence was not supplied.", []string{"lifecycle_evidence_unavailable"}, []string{"A missing lifecycle record can hide short-lived processes."})
	}
	limits := []string{"missed_short_lived_processes"}
	total := churn.Arrivals + churn.Departures
	if total == 0 {
		return clearWith(RuleProcessChurn, q, evidence, "No arrivals or departures were in the supplied lifecycle evidence. Short-lived processes can still have been missed.", limits)
	}
	return detectedResult(RuleProcessChurn, q, evidence, SeverityInfo, fmt.Sprintf(
		"Lifecycle evidence recorded %d arrivals and %d departures. Short-lived processes between observations can be missing from this count.",
		churn.Arrivals, churn.Departures,
	), limits, []string{"Do not treat this count as every process that existed during the window."})
}

func cpuContention(q EvidenceQuery, evidence MemoryEvidence, host *HostContention) Diagnostic {
	if host == nil || !host.Aligned || host.HostCPUPercent == nil || host.ProcessCPUPercent == nil {
		return insufficient(RuleCPUContention, q, evidence, "CPU contention was not evaluated because aligned host and process CPU were not both supplied.", []string{"host_correlation_unavailable"}, []string{"Current host CPU is not a substitute for host CPU at the process sample time."})
	}
	if *host.HostCPUPercent < hostContentionCPU || *host.ProcessCPUPercent < processContentionCPU {
		return clear(RuleCPUContention, q, evidence, fmt.Sprintf(
			"Aligned host CPU %.0f%% and process CPU %.0f%% are below the contention thresholds of %.0f%% and %.0f%%.",
			*host.HostCPUPercent, *host.ProcessCPUPercent, hostContentionCPU, processContentionCPU,
		))
	}
	return detectedResult(RuleCPUContention, q, evidence, SeverityWarning, fmt.Sprintf(
		"Aligned host CPU was %.0f%% while this process used %.0f%%. This is correlation at the supplied sample, not a cause.",
		*host.HostCPUPercent, *host.ProcessCPUPercent,
	), []string{"host_and_process_cpu_aligned"}, []string{"Host CPU includes work outside this process."})
}

func growing(series SeriesEvidence) (bool, bool) {
	if series.Change == nil || series.FirstValue == nil {
		return false, false
	}
	change := *series.Change
	if change >= rssHighGrowthMB {
		return true, true
	}
	if change < rssGrowthMB {
		return false, false
	}
	if *series.FirstValue <= 0 {
		return true, false
	}
	return float64(change)/float64(*series.FirstValue) >= rssGrowthFraction, false
}

func committedAt(measuredAt int64, points []GaugePoint) (int64, bool) {
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].MeasuredAtMs == measuredAt {
			return points[i].Value, true
		}
	}
	return 0, false
}

func rssClearText(series SeriesEvidence) string {
	if series.Change == nil {
		return "RSS did not meet the growth rule."
	}
	return fmt.Sprintf("RSS changed by %d MiB over %d ms, below the %d MiB and 20%% growth rule.", *series.Change, series.Coverage.ElapsedMs, rssGrowthMB)
}

func rssDetectedText(series SeriesEvidence) string {
	percent := "percentage omitted because the first RSS value is zero"
	if series.FirstValue != nil && *series.FirstValue > 0 && series.Change != nil {
		percent = fmt.Sprintf("%.0f%% of the first value %d MiB", 100*float64(*series.Change)/float64(*series.FirstValue), *series.FirstValue)
	}
	return fmt.Sprintf("RSS changed by %d MiB over %d ms (%s). Thresholds are %d MiB and 20%%, or %d MiB for high growth. This is not a leak verdict.",
		*series.Change, series.Coverage.ElapsedMs, percent, rssGrowthMB, rssHighGrowthMB)
}

func base(id string, q EvidenceQuery, evidence MemoryEvidence, assessment DiagnosticAssessment, severity DiagnosticSeverity, explanation string, limitations, hints []string) Diagnostic {
	if limitations == nil {
		limitations = []string{}
	}
	if hints == nil {
		hints = []string{}
	}
	return Diagnostic{
		SchemaVersion: EvidenceSchemaVersion, RuleID: id, RuleVersion: ruleVersion,
		Identity: q.Identity, Scope: telemetry.ScopeProcess,
		SinceMs: q.SinceMs, UntilMs: q.UntilMs,
		Assessment: assessment, Severity: severity, Evidence: evidence,
		Explanation: explanation, Limitations: limitations, InvestigationHints: hints,
	}
}

func insufficient(id string, q EvidenceQuery, evidence MemoryEvidence, explanation string, limitations, hints []string) Diagnostic {
	return base(id, q, evidence, EvidenceInsufficient, SeverityNone, explanation, limitations, hints)
}

func clear(id string, q EvidenceQuery, evidence MemoryEvidence, explanation string) Diagnostic {
	return base(id, q, evidence, NoDiagnostic, SeverityNone, explanation, nil, nil)
}

func clearWith(id string, q EvidenceQuery, evidence MemoryEvidence, explanation string, limitations []string) Diagnostic {
	return base(id, q, evidence, NoDiagnostic, SeverityNone, explanation, limitations, nil)
}

func detectedResult(id string, q EvidenceQuery, evidence MemoryEvidence, severity DiagnosticSeverity, explanation string, limitations, hints []string) Diagnostic {
	return base(id, q, evidence, DiagnosticDetected, severity, explanation, limitations, hints)
}

func longerWindowHint() []string {
	return []string{"Collect a longer window with gaps of at most 120000 ms. Unavailable measurements are not zero."}
}

func activityHints() []string {
	return []string{"Check whether a build was active in this window. A manual heap profile is a separate investigation; this rule does not take one."}
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
