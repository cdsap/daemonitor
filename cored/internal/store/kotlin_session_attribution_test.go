package store_test

import (
	"path/filepath"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestClosedGradleSessionReadsTheStoredKotlinCompileWindow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := sessions.NewBuildSessionRegistry(st, st)
	opened, err := reg.Open(sessions.BuildSessionOpenRequest{
		Ecosystem: "gradle", RootProjectPath: "/work/app", AnchorPID: 10, AnchorStartTimeMs: 100, StartedAtMs: 1_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertSnapshot(model.Snapshot{
		SampledAtMs: 1_500,
		Processes: []model.Process{
			{PID: 10, StartTimeMs: 100, Type: "GRADLE_WRAPPER", RSSMemoryMB: 100, Status: "R"},
			{PID: 21, StartTimeMs: 50, Type: "KOTLIN_DAEMON", RSSMemoryMB: 40, Status: "R"},
			{PID: 22, StartTimeMs: 50, Type: "KOTLIN_DAEMON", RSSMemoryMB: 70, Status: "R"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	end := int64(1_600)
	for _, row := range []builds.Build{
		{BuildID: "kotlin:21:1200", DaemonPID: 21, StartTimeMs: 1_200, EndTimeMs: &end, FinalStatus: builds.StatusSuccess, Tool: builds.ToolKotlin, InferredSource: builds.SourceUnknown, LogSnippet: "Starting compilation with args: /work/app/src/App.kt"},
		{BuildID: "kotlin:22:1200", DaemonPID: 22, StartTimeMs: 1_200, EndTimeMs: &end, FinalStatus: builds.StatusSuccess, Tool: builds.ToolKotlin, InferredSource: builds.SourceUnknown, LogSnippet: "Starting compilation with args: /work/other/src/App.kt"},
	} {
		if err := st.InsertBuild(row); err != nil {
			t.Fatal(err)
		}
	}
	summary, err := reg.Close(opened.SessionID, sessions.BuildSessionCloseRequest{EndedAtMs: 2_000, Outcome: "success"})
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalPeakRSSMB != 140 {
		t.Fatalf("peak=%d want 140", summary.TotalPeakRSSMB)
	}
	sawMatch := false
	for _, process := range summary.Processes {
		switch process.PID {
		case 21:
			sawMatch = true
			if process.Association != sessions.AssociationConfirmed {
				t.Fatalf("association=%s", process.Association)
			}
		case 22:
			t.Fatal("bystander kotlin daemon stayed in the session")
		}
	}
	if !sawMatch {
		t.Fatal("matching kotlin daemon omitted")
	}
}
