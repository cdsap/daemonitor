package sessions

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestAttributionRequiresContemporaneousIncarnationEvidence(t *testing.T) {
	root := "/project"
	unrelated := "/project-other"
	s := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{SessionID: "one", Ecosystem: "gradle", RootProjectPath: root, AnchorPID: 10, AnchorStartTimeMs: 100, StartedAtMs: 200}}
	raw := []model.Process{
		{PID: 10, StartTimeMs: 100, SampledAtMs: 300, Type: "GRADLE_WRAPPER"},
		{PID: 11, ParentPID: 10, StartTimeMs: 200, SampledAtMs: 300, Type: "GRADLE_WORKER"},
		// PID 10 has since been reused; a child of its new incarnation is unrelated.
		{PID: 10, StartTimeMs: 400, SampledAtMs: 500, Type: "GRADLE_WRAPPER", ProjectPath: &root},
		{PID: 12, ParentPID: 10, StartTimeMs: 450, SampledAtMs: 500, Type: "GRADLE_WORKER", ProjectPath: &root},
		// An old PID-only parent edge cannot be used for a new child incarnation.
		{PID: 11, StartTimeMs: 550, SampledAtMs: 600, Type: "GRADLE_WORKER"},
		{PID: 13, ParentPID: 11, StartTimeMs: 560, SampledAtMs: 600, Type: "GRADLE_WORKER"},
		{PID: 30, StartTimeMs: 250, SampledAtMs: 300, Type: "GRADLE_WORKER", ProjectPath: &unrelated, CommandLine: "worker /project-other/file"},
		{PID: 40, SampledAtMs: 300, Type: "GRADLE_WORKER", ProjectPath: &root},
		// Long-lived shared daemons are never confirmed by a project path alone.
		{PID: 20, StartTimeMs: 50, SampledAtMs: 300, Type: "GRADLE_DAEMON", ProjectPath: &root},
		{PID: 21, StartTimeMs: 50, SampledAtMs: 300, Type: "KOTLIN_DAEMON", ProjectPath: &root},
		{PID: 22, StartTimeMs: 50, SampledAtMs: 300, Type: "BAZEL_SERVER", ProjectPath: &root},
	}
	summary := summarizeBuildSession(s, 700, BuildSessionCloseRequest{}, false, raw, nil, nil)
	for _, p := range summary.Processes {
		wantConfirmed := (p.PID == 10 && p.StartTimeMs == 100) || (p.PID == 11 && p.StartTimeMs == 200)
		if p.PID == 21 {
			t.Fatal("project path included a Kotlin daemon without a compile window")
		}
		if (p.Association == AssociationConfirmed) != wantConfirmed {
			t.Errorf("pid=%d start=%d association=%s", p.PID, p.StartTimeMs, p.Association)
		}
	}
}

func TestUnknownAnchorIdentityDoesNotConfirmByPID(t *testing.T) {
	for _, anchorStart := range []int64{0, 100} {
		s := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{AnchorPID: 10, AnchorStartTimeMs: anchorStart, StartedAtMs: 200}}
		summary := summarizeBuildSession(s, 400, BuildSessionCloseRequest{}, false, []model.Process{
			{PID: 10, StartTimeMs: 0, SampledAtMs: 300, Type: "GRADLE_WRAPPER"},
			{PID: 11, ParentPID: 10, StartTimeMs: 250, SampledAtMs: 300, Type: "GRADLE_WORKER"},
		}, nil, nil)
		if len(summary.Processes) != 2 {
			t.Fatal("samples lost")
		}
		for _, p := range summary.Processes {
			if p.Association == AssociationConfirmed {
				t.Fatalf("unknown anchor start=%d confirmed %+v", anchorStart, p)
			}
		}
	}
}
