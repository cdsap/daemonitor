package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestLifecycleQueryRejectsMalformedInput(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "api.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.ObserveProcesses("host-a", 2_000, []model.Process{{
		PID: 7, Type: "GRADLE_DAEMON", CommandLine: "java", StartTimeMs: 1_000, Status: "R",
	}}); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: s}
	base := "/v1/lifecycle?schema_version=1&host_id=host-a&since_ms=1&until_ms=10000&limit=10"

	ok := httptest.NewRecorder()
	srv.handleLifecycle(ok, httptest.NewRequest(http.MethodGet, base, nil))
	if ok.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", ok.Code, ok.Body.String())
	}
	var body model.Lifecycle
	if err := json.Unmarshal(ok.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Count != 1 || body.Lanes[0].ExitTimeMs != nil || body.Lanes[0].HostID != "host-a" {
		t.Fatalf("body=%+v", body)
	}
	if len(body.Limitations) != 1 || body.Limitations[0] != "unobserved_processes_are_omitted" {
		t.Fatalf("limitations=%v", body.Limitations)
	}

	post := httptest.NewRecorder()
	srv.handleLifecycle(post, httptest.NewRequest(http.MethodPost, base, nil))
	if post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("post status=%d", post.Code)
	}
	dup := httptest.NewRecorder()
	srv.handleLifecycle(dup, httptest.NewRequest(http.MethodGet, base+"&pid=7&pid=8", nil))
	if dup.Code != http.StatusBadRequest {
		t.Fatalf("duplicate status=%d", dup.Code)
	}
	extra := httptest.NewRecorder()
	srv.handleLifecycle(extra, httptest.NewRequest(http.MethodGet, base+"&raw=1", nil))
	if extra.Code != http.StatusBadRequest || !strings.Contains(extra.Body.String(), "unknown") {
		t.Fatalf("extra status=%d body=%s", extra.Code, extra.Body.String())
	}
}
