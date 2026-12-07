package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func (s *Server) handleTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", 405)
		return
	}
	values, err := parseTimelineQuery(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := s.Store.Timeline(ctx, values)
	if errors.Is(err, store.ErrTimelineLimit) {
		http.Error(w, err.Error(), 422)
		return
	}
	if err != nil {
		http.Error(w, "timeline query unavailable", 500)
		return
	}
	writeJSON(w, result)
}

func parseTimelineQuery(r *http.Request) (model.TimelineQuery, error) {
	q := model.TimelineQuery{}
	v, parseErr := url.ParseQuery(r.URL.RawQuery)
	if parseErr != nil {
		return q, errors.New("malformed timeline query")
	}
	allowed := map[string]bool{"schema_version": true, "host_id": true, "since_ms": true, "until_ms": true, "limit": true, "instance_id": true, "session_id": true, "role": true, "ecosystem": true}
	for key, values := range v {
		if !allowed[key] || len(values) != 1 || values[0] == "" {
			return q, errors.New("unknown, empty or duplicate timeline parameter")
		}
	}
	var err error
	q.SchemaVersion, err = strconv.Atoi(v.Get("schema_version"))
	if err != nil {
		return q, errors.New("invalid schema_version")
	}
	q.SinceMs, err = strconv.ParseInt(v.Get("since_ms"), 10, 64)
	if err != nil {
		return q, errors.New("invalid since_ms")
	}
	q.UntilMs, err = strconv.ParseInt(v.Get("until_ms"), 10, 64)
	if err != nil {
		return q, errors.New("invalid until_ms")
	}
	q.Limit, err = strconv.Atoi(v.Get("limit"))
	if err != nil {
		return q, errors.New("invalid limit")
	}
	q.HostID = v.Get("host_id")
	q.InstanceID = v.Get("instance_id")
	q.SessionID = v.Get("session_id")
	q.Role = v.Get("role")
	q.Ecosystem = v.Get("ecosystem")
	return q, q.Validate()
}
