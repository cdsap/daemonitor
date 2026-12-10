package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestDiagnosticsUsesStoredHostAndRejectsBadRequests(t *testing.T) {
	st := openStore(t)
	java := "21"
	vm := "HotSpot"
	gc := int64(1)
	for i, at := range []int64{1_000_000, 1_060_000, 1_120_000, 1_180_000, 1_240_000} {
		rss := int64(100 + i*300)
		if err := st.InsertSnapshotForHost("host-a", model.Snapshot{SampledAtMs: at, Processes: []model.Process{{
			PID: 7, StartTimeMs: 50, RSSMemoryMB: rss, Status: "R",
			JavaVersion: &java, JavaVMName: &vm, TotalGCCount: &gc,
		}}}); err != nil {
			t.Fatal(err)
		}
		gc++
		if err := st.InsertSnapshotForHost("host-b", model.Snapshot{SampledAtMs: at, Processes: []model.Process{{
			PID: 7, StartTimeMs: 50, RSSMemoryMB: 9_000, Status: "R",
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{Store: st}
	url := "/v1/diagnostics?schema_version=1&host_id=host-a&pid=7&create_time_ms=50&since_ms=1000000&until_ms=1240000&limit=10"
	rec := httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body analysis.DiagnosticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var rss analysis.Diagnostic
	for _, d := range body.Diagnostics {
		if d.RuleID == analysis.RuleRSSGrowth {
			rss = d
		}
		if d.Identity.HostID != "host-a" {
			t.Fatalf("identity stamped from another host: %+v", d.Identity)
		}
	}
	if rss.Assessment != analysis.DiagnosticDetected {
		t.Fatalf("rss=%s %s", rss.Assessment, rss.Explanation)
	}
	jvm := diagnosticByID(body, analysis.RuleJVMConfigDiversity)
	if jvm.Assessment != analysis.NoDiagnostic || !strings.Contains(jvm.Explanation, "1 distinct") {
		t.Fatalf("jvm=%s %s", jvm.Assessment, jvm.Explanation)
	}

	rec = httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodPost, url, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("post=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, url+"&pid=8", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, url+"&extra=1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, strings.Replace(url, "limit=10", "limit=1", 1), nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "exceeds query limit") {
		t.Fatalf("overflow=%d %s", rec.Code, rec.Body.String())
	}
	if diagnosticsCapability().MaxSamples != analysis.MaxEvidenceSamples || len(diagnosticsCapability().Rules) != len(analysis.RuleCatalog()) {
		t.Fatal("capability catalog drifted")
	}
}

func TestDiagnosticsDoesNotTreatAMissingJVMConfigAsObserved(t *testing.T) {
	st := openStore(t)
	for i, at := range []int64{1_000_000, 1_060_000, 1_120_000, 1_180_000, 1_240_000} {
		if err := st.InsertSnapshotForHost("host-a", model.Snapshot{SampledAtMs: at, Processes: []model.Process{{
			PID: 7, StartTimeMs: 50, RSSMemoryMB: int64(100 + i), Status: "R",
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{Store: st}
	url := "/v1/diagnostics?schema_version=1&host_id=host-a&pid=7&create_time_ms=50&since_ms=1000000&until_ms=1240000&limit=10"
	rec := httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body analysis.DiagnosticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	jvm := diagnosticByID(body, analysis.RuleJVMConfigDiversity)
	if jvm.Assessment != analysis.EvidenceInsufficient {
		t.Fatalf("assessment=%s explanation=%s", jvm.Assessment, jvm.Explanation)
	}
	if !strings.Contains(strings.Join(jvm.Limitations, ","), "jvm_config_unavailable") {
		t.Fatalf("limitations=%v", jvm.Limitations)
	}
	if strings.Contains(jvm.Explanation, "0 distinct") {
		t.Fatalf("explanation claims an observation: %s", jvm.Explanation)
	}
}

func TestDiagnosticsReportsDistinctStoredJVMConfigurations(t *testing.T) {
	st := openStore(t)
	first, second := "17", "21"
	hotspot, openj9 := "HotSpot", "OpenJ9"
	for i, at := range []int64{1_000_000, 1_060_000, 1_120_000, 1_180_000, 1_240_000} {
		version, vm := first, hotspot
		if i > 2 {
			version, vm = second, openj9
		}
		if err := st.InsertSnapshotForHost("host-a", model.Snapshot{SampledAtMs: at, Processes: []model.Process{{
			PID: 9, StartTimeMs: 50, RSSMemoryMB: 100, Status: "R", JavaVersion: &version, JavaVMName: &vm,
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{Store: st}
	url := "/v1/diagnostics?schema_version=1&host_id=host-a&pid=9&create_time_ms=50&since_ms=1000000&until_ms=1240000&limit=10"
	rec := httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body analysis.DiagnosticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	jvm := diagnosticByID(body, analysis.RuleJVMConfigDiversity)
	if jvm.Assessment != analysis.DiagnosticDetected || !strings.Contains(jvm.Explanation, "2 distinct") {
		t.Fatalf("jvm=%s %s", jvm.Assessment, jvm.Explanation)
	}
}

func diagnosticByID(body analysis.DiagnosticsResponse, id string) analysis.Diagnostic {
	for _, d := range body.Diagnostics {
		if d.RuleID == id {
			return d
		}
	}
	return analysis.Diagnostic{}
}

func TestDiagnosticsAcceptsAWindowLargerThanFiveHundredSamples(t *testing.T) {
	st := openStore(t)
	const samples = 501
	const since = int64(1_000_000)
	for i := 0; i < samples; i++ {
		if err := st.InsertSnapshotForHost("host-a", model.Snapshot{SampledAtMs: since + int64(i)*1000, Processes: []model.Process{{
			PID: 7, StartTimeMs: 50, RSSMemoryMB: 100, Status: "R",
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{Store: st}
	url := "/v1/diagnostics?schema_version=1&host_id=host-a&pid=7&create_time_ms=50&since_ms=1000000&until_ms=1600000&limit=5000"
	rec := httptest.NewRecorder()
	s.handleDiagnostics(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body analysis.DiagnosticsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Diagnostics) != len(analysis.RuleCatalog()) {
		t.Fatalf("rules=%d", len(body.Diagnostics))
	}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}
