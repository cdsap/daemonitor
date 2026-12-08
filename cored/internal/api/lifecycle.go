package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func lifecycleCapability() *model.LifecycleCapability {
	return &model.LifecycleCapability{
		SchemaVersions: []int{model.LifecycleSchemaVersion},
		MaxWindowMs:    model.MaxLifecycleWindowMs,
		MaxLanes:       model.MaxLifecycleLanes,
		GapThresholdMs: model.LifecycleGapThresholdMs,
	}
}

func (s *Server) handleLifecycle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method must be GET", http.StatusMethodNotAllowed)
		return
	}
	filter, err := parseLifecycleQuery(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	lanes, err := s.Store.LifecycleLanes(filter)
	if errors.Is(err, store.ErrLifecycleOverflow) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if lanes == nil {
		lanes = []model.LifecycleLane{}
	}
	writeJSON(w, model.Lifecycle{
		SchemaVersion: model.LifecycleSchemaVersion,
		HostID:        filter.HostID,
		SinceMs:       filter.SinceMs,
		UntilMs:       filter.UntilMs,
		Count:         len(lanes),
		Limitations:   []string{"unobserved_processes_are_omitted"},
		Lanes:         lanes,
	})
}

func parseLifecycleQuery(r *http.Request) (store.LifecycleFilter, error) {
	values := r.URL.Query()
	required := []string{"schema_version", "host_id", "since_ms", "until_ms", "limit"}
	optional := map[string]bool{
		"pid": true, "create_time_ms": true, "process_type": true, "ecosystem": true, "session": true,
	}
	allowed := map[string]bool{}
	for _, key := range required {
		allowed[key] = true
	}
	for key := range optional {
		allowed[key] = true
	}
	for key, items := range values {
		if !allowed[key] || len(items) != 1 {
			return store.LifecycleFilter{}, fmt.Errorf("duplicate or unknown lifecycle parameter %q", key)
		}
	}
	for _, key := range required {
		if len(values[key]) != 1 || strings.TrimSpace(values.Get(key)) == "" {
			return store.LifecycleFilter{}, fmt.Errorf("lifecycle parameter %q is required once", key)
		}
	}
	schema, err := strconv.Atoi(values.Get("schema_version"))
	if err != nil || schema != model.LifecycleSchemaVersion {
		return store.LifecycleFilter{}, fmt.Errorf("schema_version must be %d", model.LifecycleSchemaVersion)
	}
	since, err := strconv.ParseInt(values.Get("since_ms"), 10, 64)
	if err != nil {
		return store.LifecycleFilter{}, fmt.Errorf("since_ms must be an integer")
	}
	until, err := strconv.ParseInt(values.Get("until_ms"), 10, 64)
	if err != nil {
		return store.LifecycleFilter{}, fmt.Errorf("until_ms must be an integer")
	}
	limit, err := strconv.Atoi(values.Get("limit"))
	if err != nil || limit < 1 || limit > model.MaxLifecycleLanes {
		return store.LifecycleFilter{}, fmt.Errorf("limit must be 1..%d", model.MaxLifecycleLanes)
	}
	filter := store.LifecycleFilter{
		HostID:  values.Get("host_id"),
		SinceMs: since,
		UntilMs: until,
		Limit:   limit,
	}
	if raw := values.Get("pid"); raw != "" {
		pid, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || pid <= 0 {
			return store.LifecycleFilter{}, fmt.Errorf("pid must be a positive integer")
		}
		filter.PID = int32(pid)
	}
	if raw := values.Get("create_time_ms"); raw != "" {
		create, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || create <= 0 {
			return store.LifecycleFilter{}, fmt.Errorf("create_time_ms must be a positive integer")
		}
		filter.CreateTimeMs = create
	}
	if raw := values.Get("process_type"); raw != "" {
		filter.ProcessType = raw
	}
	if raw := values.Get("ecosystem"); raw != "" {
		parsed, ok := model.ParseBuildSystemFilter(raw)
		if !ok {
			return store.LifecycleFilter{}, fmt.Errorf("ecosystem must be gradle, bazel, xcode, or amper")
		}
		filter.Ecosystem = string(parsed)
	}
	filter.SessionID = values.Get("session")
	return filter, nil
}
