package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
)

func TestHostCorrelationOmitsCurrentHostForHistory(t *testing.T) {
	srv := &Server{hostID: "host-a"}
	base := "/v1/host-correlation?schema_version=1&host_id=host-a&pid=7&create_time_ms=50&since_ms=1&until_ms=1000"
	rec := httptest.NewRecorder()
	srv.handleHostCorrelation(rec, httptest.NewRequest(http.MethodGet, base, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body analysis.HostCorrelation
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Alignment != "missing" || body.Host != nil {
		t.Fatalf("live host was attached without a sample: %+v", body)
	}

	post := httptest.NewRecorder()
	srv.handleHostCorrelation(post, httptest.NewRequest(http.MethodPost, base, nil))
	if post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("post=%d", post.Code)
	}
	dup := httptest.NewRecorder()
	srv.handleHostCorrelation(dup, httptest.NewRequest(http.MethodGet, base+"&pid=8", nil))
	if dup.Code != http.StatusBadRequest || !strings.Contains(dup.Body.String(), "duplicate") {
		t.Fatalf("dup=%d %s", dup.Code, dup.Body.String())
	}
	wide := httptest.NewRecorder()
	srv.handleHostCorrelation(wide, httptest.NewRequest(http.MethodGet,
		"/v1/host-correlation?schema_version=1&host_id=host-a&pid=7&create_time_ms=50&since_ms=1&until_ms=999999999", nil))
	if wide.Code != http.StatusBadRequest {
		t.Fatalf("wide=%d %s", wide.Code, wide.Body.String())
	}
}
