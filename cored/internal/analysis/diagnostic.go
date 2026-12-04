package analysis

import "github.com/cdsap/daemonitor/cored/internal/telemetry"

// DiagnosticAssessment is independent of severity and of the legacy RSS rule.
type DiagnosticAssessment string

const (
	NoDiagnostic         DiagnosticAssessment = "NO_DIAGNOSTIC"
	EvidenceInsufficient DiagnosticAssessment = "INSUFFICIENT_DATA"
	DiagnosticDetected   DiagnosticAssessment = "DETECTED"
)

type DiagnosticSeverity string

const (
	SeverityNone    DiagnosticSeverity = "NONE"
	SeverityInfo    DiagnosticSeverity = "INFO"
	SeverityWarning DiagnosticSeverity = "WARNING"
	SeverityHigh    DiagnosticSeverity = "HIGH"
)

// Diagnostic is the versioned, rendering-neutral rule result contract. Rule
// implementations must populate explanations and hints from safe static text.
// Confidence is represented by coverage; there is no calibrated probability.
type Diagnostic struct {
	SchemaVersion      int                       `json:"schema_version"`
	RuleID             string                    `json:"rule_id"`
	RuleVersion        int                       `json:"rule_version"`
	Identity           telemetry.ProcessIdentity `json:"identity"`
	Scope              telemetry.ResourceScope   `json:"scope"`
	SinceMs            int64                     `json:"since_ms"`
	UntilMs            int64                     `json:"until_ms"`
	Assessment         DiagnosticAssessment      `json:"assessment"`
	Severity           DiagnosticSeverity        `json:"severity"`
	Evidence           MemoryEvidence            `json:"evidence"`
	Explanation        string                    `json:"explanation"`
	Limitations        []string                  `json:"limitations"`
	InvestigationHints []string                  `json:"investigation_hints"`
}

// DiagnosticsResponse is the reserved additive /v1/diagnostics envelope.
// Producers must initialize Diagnostics to an empty slice when no rules run.
type DiagnosticsResponse struct {
	SchemaVersion int          `json:"schema_version"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
}
