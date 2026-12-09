package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func diagnosticsCapability() *model.DiagnosticsCapability {
	rules := analysis.RuleCatalog()
	out := make([]model.DiagnosticRuleInfo, len(rules))
	for i, rule := range rules {
		out[i] = model.DiagnosticRuleInfo{ID: rule.ID, Version: rule.Version}
	}
	return &model.DiagnosticsCapability{
		SchemaVersions: []int{analysis.EvidenceSchemaVersion},
		MaxWindowMs:    analysis.MaxEvidenceWindowMs,
		MaxSamples:     analysis.MaxEvidenceSamples,
		Rules:          out,
	}
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method must be GET", http.StatusMethodNotAllowed)
		return
	}
	query, err := parseDiagnosticsQuery(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rows, err := s.Store.DiagnosticSamples(query.Identity.HostID, int64(query.Identity.PID), query.Identity.CreateTimeMs, query.SinceMs, query.UntilMs, query.Limit+1)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(rows) > query.Limit {
		http.Error(w, "diagnostics input exceeds query limit", http.StatusBadRequest)
		return
	}
	input := ruleInput(query, rows)
	if churn, ok, err := s.Store.IncarnationChurnCounts(query.Identity.HostID, int64(query.Identity.PID), query.Identity.CreateTimeMs, query.SinceMs, query.UntilMs); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	} else if ok {
		input.Churn = &analysis.ProcessChurn{Arrivals: churn.Arrivals, Departures: churn.Departures}
	}
	input.Host = s.alignedHostContention(r.Context(), rows)
	diagnostics, err := analysis.EvaluateRules(input)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if diagnostics == nil {
		diagnostics = []analysis.Diagnostic{}
	}
	writeJSON(w, analysis.DiagnosticsResponse{SchemaVersion: analysis.EvidenceSchemaVersion, Diagnostics: diagnostics})
}

func parseDiagnosticsQuery(r *http.Request) (analysis.EvidenceQuery, error) {
	values := r.URL.Query()
	allowed := map[string]bool{
		"schema_version": true, "host_id": true, "pid": true, "create_time_ms": true,
		"since_ms": true, "until_ms": true, "limit": true,
	}
	for key, items := range values {
		if !allowed[key] || len(items) != 1 {
			return analysis.EvidenceQuery{}, fmt.Errorf("duplicate, unknown, or missing diagnostics parameter %q", key)
		}
	}
	for key := range allowed {
		if len(values[key]) != 1 {
			return analysis.EvidenceQuery{}, fmt.Errorf("diagnostics parameter %q is required once", key)
		}
	}
	schema, err := strconv.Atoi(values.Get("schema_version"))
	if err != nil {
		return analysis.EvidenceQuery{}, fmt.Errorf("schema_version must be an integer")
	}
	pid, err := strconv.ParseInt(values.Get("pid"), 10, 32)
	if err != nil {
		return analysis.EvidenceQuery{}, fmt.Errorf("pid must be an integer")
	}
	create, err := strconv.ParseInt(values.Get("create_time_ms"), 10, 64)
	if err != nil {
		return analysis.EvidenceQuery{}, fmt.Errorf("create_time_ms must be an integer")
	}
	since, err := strconv.ParseInt(values.Get("since_ms"), 10, 64)
	if err != nil {
		return analysis.EvidenceQuery{}, fmt.Errorf("since_ms must be an integer")
	}
	until, err := strconv.ParseInt(values.Get("until_ms"), 10, 64)
	if err != nil {
		return analysis.EvidenceQuery{}, fmt.Errorf("until_ms must be an integer")
	}
	limit, err := strconv.Atoi(values.Get("limit"))
	if err != nil {
		return analysis.EvidenceQuery{}, fmt.Errorf("limit must be an integer")
	}
	q := analysis.EvidenceQuery{
		SchemaVersion: schema,
		Identity:      telemetry.ProcessIdentity{HostID: strings.TrimSpace(values.Get("host_id")), PID: int32(pid), CreateTimeMs: create},
		SinceMs:       since, UntilMs: until, Limit: limit,
	}
	if err := q.Validate(); err != nil {
		return analysis.EvidenceQuery{}, err
	}
	return q, nil
}

func ruleInput(q analysis.EvidenceQuery, rows []store.DiagnosticSample) analysis.RuleInput {
	observations := make([]analysis.MemoryObservation, 0, len(rows))
	var committed []analysis.GaugePoint
	var configs []string
	reset := false
	var previousGC *int64
	collections := int64(0)
	gcSeen := false
	for _, row := range rows {
		obs := analysis.MemoryObservation{
			Identity:     telemetry.ProcessIdentity{HostID: row.HostID, PID: int32(row.PID), CreateTimeMs: row.CreateTimeMs},
			ObservedAtMs: row.ObservedAtMs,
			RSS:          measurement(row.RSSMB, row.ObservedAtMs, true),
			Heap:         measurement(row.HeapUsedMB, row.HeapSampledAtMs.Int64, row.HeapAvailable.Valid && row.HeapAvailable.Int64 != 0 && row.HeapSampledAtMs.Valid),
		}
		observations = append(observations, obs)
		if row.HeapCommittedMB.Valid && row.HeapSampledAtMs.Valid && row.HeapAvailable.Valid && row.HeapAvailable.Int64 != 0 {
			committed = append(committed, analysis.GaugePoint{MeasuredAtMs: row.HeapSampledAtMs.Int64, Value: row.HeapCommittedMB.Int64})
		}
		if row.JavaVersion.Valid || row.JavaVMName.Valid {
			configs = append(configs, strings.TrimSpace(row.JavaVersion.String)+"|"+strings.TrimSpace(row.JavaVMName.String))
		}
		if row.TotalGCCount.Valid {
			gcSeen = true
			value := row.TotalGCCount.Int64
			if previousGC != nil && value < *previousGC {
				reset = true
			} else if previousGC != nil {
				collections += value - *previousGC
			}
			copied := value
			previousGC = &copied
		}
	}
	input := analysis.RuleInput{
		Query: q, Observations: observations, HeapCommitted: committed,
		JVMSupplied: suppliedJVMConfig(configs), JVMConfigs: configs,
	}
	if gcSeen {
		input.GC = &analysis.GCActivity{Collections: collections, Reset: reset}
	}
	return input
}

func suppliedJVMConfig(configs []string) bool {
	for _, config := range configs {
		if strings.Trim(strings.TrimSpace(config), "|") != "" {
			return true
		}
	}
	return false
}

func (s *Server) alignedHostContention(ctx context.Context, rows []store.DiagnosticSample) *analysis.HostContention {
	if s == nil || s.Collector == nil || s.Collector.Platform == nil || len(rows) == 0 {
		return nil
	}
	last := rows[len(rows)-1]
	if !last.CPUPercent.Valid || last.ObservedAtMs <= 0 {
		return nil
	}
	host := s.Collector.HostMetrics(ctx)
	if host.CPUUsagePercent.Value == nil || host.CPUUsagePercent.SampledAtMs <= 0 {
		return nil
	}
	delta := host.CPUUsagePercent.SampledAtMs - last.ObservedAtMs
	if delta < 0 {
		delta = -delta
	}
	if delta > analysis.HostAlignmentWindowMs {
		return nil
	}
	processCPU := last.CPUPercent.Float64
	return &analysis.HostContention{
		Aligned:           true,
		HostCPUPercent:    host.CPUUsagePercent.Value,
		ProcessCPUPercent: &processCPU,
	}
}

func measurement(value sql.NullInt64, measuredAt int64, available bool) analysis.Measurement {
	if !available || !value.Valid {
		return analysis.Measurement{}
	}
	v := value.Int64
	at := measuredAt
	return analysis.Measurement{Value: &v, MeasuredAtMs: &at}
}
