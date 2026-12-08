package tui

import (
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
)

func TestDiagnosticDetailLinesKeepEmptyDistinctFromUnavailable(t *testing.T) {
	loading := diagnosticDetailLines(Model{detailLoading: true})
	if !strings.Contains(strings.Join(loading, "\n"), "loading") {
		t.Fatalf("loading=%v", loading)
	}
	empty := diagnosticDetailLines(Model{detailDiagnosticsLoaded: true})
	if !strings.Contains(strings.Join(empty, "\n"), "No rules ran. This is not a healthy verdict.") {
		t.Fatalf("empty=%v", empty)
	}
	found := diagnosticDetailLines(Model{
		detailDiagnosticsLoaded: true,
		detailDiagnostics: analysis.DiagnosticsResponse{Diagnostics: []analysis.Diagnostic{{
			RuleID: "heap_pressure", Assessment: analysis.EvidenceInsufficient, Severity: analysis.SeverityNone,
			Explanation: "need more samples", Limitations: []string{"gc_pause_time_unavailable"},
		}}},
	})
	text := strings.Join(found, "\n")
	if !strings.Contains(text, "heap_pressure") || !strings.Contains(text, "INSUFFICIENT_DATA") || !strings.Contains(text, "gc_pause_time_unavailable") {
		t.Fatalf("found=%s", text)
	}
}
