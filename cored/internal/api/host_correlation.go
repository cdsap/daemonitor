package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

func hostCorrelationCapability() *model.HostCorrelationCapability {
	return &model.HostCorrelationCapability{
		SchemaVersions: []int{analysis.HostCorrelationSchemaVersion},
		MaxWindowMs:    analysis.MaxEvidenceWindowMs,
		ToleranceMs:    2 * 60 * 1000,
		Retention:      "live_only",
	}
}

func (s *Server) handleHostCorrelation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method must be GET", http.StatusMethodNotAllowed)
		return
	}
	query, err := parseHostCorrelationQuery(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	view := s.monitoringService().Current()
	writeJSON(w, analysis.CorrelateHost(query, view.Host, view.Snapshot.Processes, s.hostID, time.Now()))
}

func parseHostCorrelationQuery(r *http.Request) (analysis.HostCorrelationQuery, error) {
	values := r.URL.Query()
	required := []string{"schema_version", "host_id", "pid", "create_time_ms", "since_ms", "until_ms"}
	allowed := map[string]bool{}
	for _, key := range required {
		allowed[key] = true
	}
	for key, items := range values {
		if !allowed[key] || len(items) != 1 {
			return analysis.HostCorrelationQuery{}, fmt.Errorf("duplicate or unknown host-correlation parameter %q", key)
		}
	}
	for _, key := range required {
		if strings.TrimSpace(values.Get(key)) == "" {
			return analysis.HostCorrelationQuery{}, fmt.Errorf("host-correlation parameter %q is required once", key)
		}
	}
	schema, err := strconv.Atoi(values.Get("schema_version"))
	if err != nil || schema != analysis.HostCorrelationSchemaVersion {
		return analysis.HostCorrelationQuery{}, fmt.Errorf("schema_version must be %d", analysis.HostCorrelationSchemaVersion)
	}
	pid, err := strconv.ParseInt(values.Get("pid"), 10, 32)
	if err != nil || pid <= 0 {
		return analysis.HostCorrelationQuery{}, fmt.Errorf("pid must be a positive integer")
	}
	create, err := strconv.ParseInt(values.Get("create_time_ms"), 10, 64)
	if err != nil || create <= 0 {
		return analysis.HostCorrelationQuery{}, fmt.Errorf("create_time_ms must be a positive integer")
	}
	since, err := strconv.ParseInt(values.Get("since_ms"), 10, 64)
	if err != nil {
		return analysis.HostCorrelationQuery{}, fmt.Errorf("since_ms must be an integer")
	}
	until, err := strconv.ParseInt(values.Get("until_ms"), 10, 64)
	if err != nil || until <= since || until-since > analysis.MaxEvidenceWindowMs {
		return analysis.HostCorrelationQuery{}, fmt.Errorf("host-correlation window must be positive and at most %d ms", analysis.MaxEvidenceWindowMs)
	}
	return analysis.HostCorrelationQuery{
		HostID: values.Get("host_id"), PID: int32(pid), CreateTimeMs: create, SinceMs: since, UntilMs: until,
	}, nil
}
