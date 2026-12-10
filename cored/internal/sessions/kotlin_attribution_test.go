package sessions

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestGradleSessionUsesTheCompileWindowToChooseAKotlinDaemon(t *testing.T) {
	root := "/project"
	session := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "gradle", Ecosystem: "gradle", RootProjectPath: root, StartedAtMs: 200,
	}}
	raw := []model.Process{
		{PID: 10, StartTimeMs: 100, SampledAtMs: 300, Type: "GRADLE_WRAPPER", RSSMemoryMB: 100},
		{PID: 20, StartTimeMs: 50, SampledAtMs: 300, Type: "GRADLE_DAEMON", RSSMemoryMB: 10, ProjectPath: &root},
		{PID: 21, StartTimeMs: 50, SampledAtMs: 300, Type: "KOTLIN_DAEMON", RSSMemoryMB: 40, ProjectPath: &root},
		{PID: 22, StartTimeMs: 50, SampledAtMs: 300, Type: "KOTLIN_DAEMON", RSSMemoryMB: 70, ProjectPath: &root},
		{PID: 23, StartTimeMs: 50, SampledAtMs: 300, Type: "KOTLIN_DAEMON", RSSMemoryMB: 15},
	}
	compiles := []KotlinCompileWindow{
		{DaemonPID: 21, StartTimeMs: 250, EndTimeMs: 400, Evidence: "Starting compilation with args: /project/src/App.kt"},
		{DaemonPID: 22, StartTimeMs: 250, EndTimeMs: 400, Evidence: "Starting compilation with args: /other/src/App.kt"},
		{DaemonPID: 23, StartTimeMs: 800, EndTimeMs: 900, Evidence: "Starting compilation with args: /project/src/Late.kt"},
	}
	summary := summarizeBuildSession(session, 700, BuildSessionCloseRequest{}, false, raw, nil, compiles)
	if summary.TotalPeakRSSMB != 150 {
		t.Fatalf("peak=%d want 150", summary.TotalPeakRSSMB)
	}
	sawMatch := false
	for _, process := range summary.Processes {
		switch process.PID {
		case 21:
			sawMatch = true
			if process.Association != AssociationConfirmed {
				t.Fatalf("matching daemon association=%s", process.Association)
			}
		case 22, 23:
			t.Fatalf("kotlin daemon %d stayed in the total", process.PID)
		case 20:
			if process.Association == AssociationConfirmed {
				t.Fatal("gradle daemon was confirmed by project path")
			}
		}
	}
	if !sawMatch {
		t.Fatal("matching kotlin daemon omitted")
	}

	bazel := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "bazel", Ecosystem: "bazel", RootProjectPath: root, StartedAtMs: 200,
	}}
	bazelSummary := summarizeBuildSession(bazel, 700, BuildSessionCloseRequest{}, false, raw, nil, nil)
	if bazelSummary.TotalPeakRSSMB != 235 {
		t.Fatalf("bazel peak=%d want 235", bazelSummary.TotalPeakRSSMB)
	}
}
