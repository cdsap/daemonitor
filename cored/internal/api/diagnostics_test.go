package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/poll"
	"github.com/cdsap/daemonitor/cored/internal/store"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func diagnosticPrivatePath() *string { value := "/Users/private/secret-project"; return &value }

func TestDiagnosticsUsesStoredHostAndRejectsBadRequests(t *testing.T) {
	st := openStore(t)
	java := "21"
	vm := "HotSpot"
	gc := int64(1)
	for i, at := range []int64{1_000_000, 1_060_000, 1_120_000, 1_180_000, 1_240_000} {
		rss := int64(100 + i*300)
		if err := st.InsertSnapshotForHost("host-a", model.Snapshot{SampledAtMs: at, Processes: []model.Process{{
			PID: 7, StartTimeMs: 50, RSSMemoryMB: rss, Status: "R",
			CommandLine: "java --password PRIVATE_SECRET", ProjectPath: diagnosticPrivatePath(),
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
	if strings.Contains(rec.Body.String(), "PRIVATE_SECRET") || strings.Contains(rec.Body.String(), "/Users/private") {
		t.Fatalf("diagnostics leaked arguments or paths: %s", rec.Body.String())
	}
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

type fixedHost struct{ host telemetry.HostMetrics }

func (p fixedHost) CollectProcess(context.Context, telemetry.ProcessIdentity) telemetry.ProcessPlatformMetrics {
	return telemetry.ProcessPlatformMetrics{}
}
func (p fixedHost) CollectHost(context.Context) telemetry.HostMetrics { return p.host }
func (p fixedHost) Capabilities() []telemetry.MetricCapability        { return nil }

func TestDiagnosticsUsesStoredLifecycleAndAlignedHostCPU(t *testing.T) {
	st := openStore(t)
	cpu := 60.0
	for i, at := range []int64{1_000_000, 1_060_000, 1_120_000, 1_180_000, 1_240_000} {
		if err := st.InsertSnapshotForHost("host-a", model.Snapshot{SampledAtMs: at, Processes: []model.Process{{
			PID: 7, StartTimeMs: 50, RSSMemoryMB: int64(100 + i), CPUPercent: &cpu, Status: "R",
		}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.ObserveProcesses("host-a", 1_000_000, []model.Process{{
		PID: 7, StartTimeMs: 50, Type: "GRADLE_DAEMON", CommandLine: "GradleDaemon",
	}}); err != nil {
		t.Fatal(err)
	}
	aligned := &poll.Collector{Platform: fixedHost{host: telemetry.HostMetrics{
		SampledAtMs: 1_240_000, CPUUsagePercent: telemetry.RealAvailable(90, 1_240_000, "test"),
	}}}
	body := diagnoseBody(t, &Server{Store: st, Collector: aligned})
	byID := map[string]analysis.Diagnostic{}
	for _, d := range body.Diagnostics {
		byID[d.RuleID] = d
	}
	churn := byID[analysis.RuleProcessChurn]
	if churn.Assessment != analysis.DiagnosticDetected || !strings.Contains(churn.Explanation, "1 arrivals") {
		t.Fatalf("churn=%s %s", churn.Assessment, churn.Explanation)
	}
	if !strings.Contains(strings.Join(churn.Limitations, ","), "missed_short_lived_processes") {
		t.Fatalf("churn limitations=%v", churn.Limitations)
	}
	contention := byID[analysis.RuleCPUContention]
	if contention.Assessment != analysis.DiagnosticDetected {
		t.Fatalf("cpu=%s %s", contention.Assessment, contention.Explanation)
	}
	idle := byID[analysis.RuleIdleRetention]
	if idle.Assessment != analysis.EvidenceInsufficient || !strings.Contains(strings.Join(idle.Limitations, ","), "idle_evidence_unavailable") {
		t.Fatalf("idle=%s %v", idle.Assessment, idle.Limitations)
	}

	late := &poll.Collector{Platform: fixedHost{host: telemetry.HostMetrics{
		SampledAtMs:     1_240_000 + analysis.HostAlignmentWindowMs + 1,
		CPUUsagePercent: telemetry.RealAvailable(90, 1_240_000+analysis.HostAlignmentWindowMs+1, "test"),
	}}}
	lateBody := diagnoseBody(t, &Server{Store: st, Collector: late})
	for _, d := range lateBody.Diagnostics {
		if d.RuleID == analysis.RuleCPUContention && d.Assessment != analysis.EvidenceInsufficient {
			t.Fatalf("unaligned host was used: %s %s", d.Assessment, d.Explanation)
		}
	}
}

func diagnoseBody(t *testing.T, s *Server) analysis.DiagnosticsResponse {
	t.Helper()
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
	return body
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
