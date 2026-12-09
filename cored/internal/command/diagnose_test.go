package command

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestSelectCreateTimeRequiresAnExplicitIncarnation(t *testing.T) {
	processes := []model.Process{
		{PID: 7, StartTimeMs: 100},
		{PID: 7, StartTimeMs: 200},
		{PID: 8, StartTimeMs: 300},
	}
	if _, err := selectCreateTime(processes, 7); err == nil || !strings.Contains(err.Error(), "--start-time-ms") {
		t.Fatalf("ambiguous pid: %v", err)
	}
	if _, err := selectCreateTime(processes, 9); err == nil || !strings.Contains(err.Error(), "--start-time-ms") {
		t.Fatalf("missing pid: %v", err)
	}
	got, err := selectCreateTime(processes, 8)
	if err != nil || got != 300 {
		t.Fatalf("got %d err %v", got, err)
	}
}

func TestDiagnoseDefaultLimitCoversTheWindow(t *testing.T) {
	if diagnoseSampleLimit(Options{}) != analysis.MaxEvidenceSamples {
		t.Fatalf("default limit = %d, want %d", diagnoseSampleLimit(Options{}), analysis.MaxEvidenceSamples)
	}
	if diagnoseSampleLimit(Options{Limit: 500}) != 500 {
		t.Fatal("an explicit limit was replaced")
	}
}

func TestDiagnoseWindowDefaultsToThirtyMinutes(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	since, until, err := diagnoseWindow(Options{}, now)
	if err != nil || until-since != 30*60*1000 {
		t.Fatalf("since=%d until=%d err=%v", since, until, err)
	}
	if _, _, err := diagnoseWindow(Options{Since: 31 * time.Minute}, now); err == nil {
		t.Fatal("window over 30m was accepted")
	}
}

func TestWriteDiagnosticsTreatsAnEmptyListAsNotHealthy(t *testing.T) {
	var buf bytes.Buffer
	err := writeDiagnostics(&buf, 7, 100, analysis.DiagnosticsResponse{SchemaVersion: 1}, "plain")
	if err != nil || !strings.Contains(buf.String(), "No rules ran. This is not a healthy verdict.") {
		t.Fatalf("out=%q err=%v", buf.String(), err)
	}
	buf.Reset()
	err = writeDiagnostics(&buf, 7, 100, analysis.DiagnosticsResponse{
		Diagnostics: []analysis.Diagnostic{{
			RuleID: "rss_growth", Assessment: analysis.DiagnosticDetected, Severity: analysis.SeverityWarning,
			Explanation: "rss grew", Limitations: []string{"missed_short_lived_processes"},
		}},
	}, "plain")
	if err != nil || !strings.Contains(buf.String(), "assessment=DETECTED") || !strings.Contains(buf.String(), "missed_short_lived_processes") {
		t.Fatalf("out=%q err=%v", buf.String(), err)
	}
}

func TestParseArgsAcceptsDiagnoseSelector(t *testing.T) {
	opts, err := ParseArgs([]string{"diagnose", "--pid", "7", "--start-time-ms", "100", "--since", "30m"})
	if err != nil || opts.Args[0] != "diagnose" || opts.PID != 7 || opts.StartTimeMs != 100 || opts.Since != 30*time.Minute {
		t.Fatalf("opts=%+v err=%v", opts, err)
	}
}
