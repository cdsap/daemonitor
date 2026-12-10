package monitoring

import (
	"context"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

type gradleReader struct{ lines []string }

func (r *gradleReader) Poll(active map[int64]struct{}) (map[int64][]string, error) {
	if _, ok := active[42]; !ok {
		return nil, nil
	}
	lines := r.lines
	r.lines = nil
	return map[int64][]string{42: lines}, nil
}
func TestServiceReconstructsGradleBuildAndDaemonDisappearance(t *testing.T) {
	for _, gone := range []bool{false, true} {
		t.Run(map[bool]string{false: "completed", true: "disappeared"}[gone], func(t *testing.T) {
			reader := &gradleReader{lines: []string{
				"2026-06-24T14:42:12.402-0700 [INFO] [daemon] DefaultDaemonContext[uid=daemon-42,javaHome=/jdk,daemonOpts=-Xmx512m]",
				"2026-06-24T14:42:12.464-0700 [INFO] [daemon] Marking the daemon as busy, address: [port:123]",
				"2026-06-24T14:42:12.465-0700 [INFO] [daemon] Daemon is about to start building Build{id=gradle-build, currentDir=/project}. Dispatching build started information...",
			}}
			if !gone {
				reader.lines = append(reader.lines, "BUILD SUCCESSFUL in 38s", "2026-06-24T14:42:50.327-0700 [INFO] [daemon] Marking the daemon as idle, address: [port:123]")
			}
			source := &serviceSource{snapshot: model.Snapshot{SampledAtMs: 1000, Processes: []model.Process{{PID: 42, Type: "GRADLE_DAEMON"}}}}
			store := &serviceStore{}
			service := NewService(Config{Source: source, Store: store, Logs: reader, Agg: builds.NewAggregator(nil, nil, builds.DefaultLogSnippetLimit)})
			service.Refresh(context.Background())
			if gone {
				source.snapshot = model.Snapshot{SampledAtMs: 2000}
				service.Refresh(context.Background())
			}
			want := builds.StatusSuccess
			if gone {
				want = builds.StatusInterrupted
			}
			if len(store.builds) != 1 || store.builds[0].BuildID != "gradle-build" || store.builds[0].ProjectPath != "/project" || store.builds[0].FinalStatus != want {
				t.Fatalf("builds=%+v", store.builds)
			}
		})
	}
}

type kotlinReader struct{ lines []logs.KotlinLine }

func (r *kotlinReader) Poll([]model.Process) []logs.KotlinLine {
	lines := r.lines
	r.lines = nil
	return lines
}

func TestServiceRecordsAKotlinCompileWindow(t *testing.T) {
	reader := &kotlinReader{lines: []logs.KotlinLine{
		{PID: 7, Line: "2026-12-09 10:00:00.000 [compiler] INFO: Starting compilation with args: -module-name app"},
		{PID: 7, Line: "2026-12-09 10:00:02.500 [compiler] INFO: Done with result 0"},
	}}
	store := &serviceStore{}
	service := NewService(Config{
		Source:     &serviceSource{snapshot: model.Snapshot{SampledAtMs: 1000, Processes: []model.Process{{PID: 7, Type: "KOTLIN_DAEMON"}}}},
		Store:      store,
		KotlinLogs: reader,
	})
	service.Refresh(context.Background())
	if len(store.builds) != 1 || store.builds[0].Tool != builds.ToolKotlin || store.builds[0].FinalStatus != builds.StatusSuccess {
		t.Fatalf("builds=%+v", store.builds)
	}
}

type profileReader struct{ build builds.Build }

func (r profileReader) Poll(context.Context, []model.Process) []builds.Build {
	return []builds.Build{r.build}
}

type eventReader struct{ build builds.Build }

func (r eventReader) Poll(context.Context) ([]builds.Build, error) {
	return []builds.Build{r.build}, nil
}
func TestServiceEnrichesBothBazelIngestionPaths(t *testing.T) {
	end := int64(2000)
	cmd := "bazel build --token=private-value //app"
	b := builds.Build{BuildID: "profile", DaemonPID: 42, StartTimeMs: 1000, EndTimeMs: &end, CommandLine: &cmd, Tool: builds.ToolBazel}
	event := b
	event.BuildID = "bep"
	store := &serviceStore{samples: []builds.Sample{{RSSMemoryMB: 100}, {RSSMemoryMB: 300}}, summaries: []sessions.RSSSummary{{ProcessType: "BAZEL_SERVER"}}}
	service := NewService(Config{Source: &serviceSource{snapshot: model.Snapshot{SampledAtMs: 2000}}, Store: store, HostID: "host", Profiles: profileReader{b}, BEP: eventReader{event}})
	service.Refresh(context.Background())
	if len(store.builds) != 2 {
		t.Fatalf("builds=%+v", store.builds)
	}
	for _, got := range store.builds {
		if got.DaemonIdentity != "host:42:100" || got.PeakMemoryMB == nil || *got.PeakMemoryMB != 300 || got.AvgMemoryMB == nil || *got.AvgMemoryMB != 200 || len(got.WindowSummaries) != 1 {
			t.Fatalf("build=%+v", got)
		}
		if got.CommandLine == nil || strings.Contains(*got.CommandLine, "private-value") {
			t.Fatalf("command line was not redacted: %v", got.CommandLine)
		}
	}
}

type detailedSamples []model.Process

func (d detailedSamples) SamplesInWindowDetailed(int64, int64) ([]model.Process, error) {
	return d, nil
}
func TestServicePassiveSessionRespectsExplicitAnchorAndAssociations(t *testing.T) {
	source := &serviceSource{snapshot: model.Snapshot{SampledAtMs: 1000, Processes: []model.Process{{PID: 42, StartTimeMs: 500, Type: "XCODE_BUILD", CommandLine: "xcodebuild"}}}}
	registry := sessions.NewBuildSessionRegistry(detailedSamples{{PID: 42, StartTimeMs: 500, Type: "XCODE_BUILD", RSSMemoryMB: 100}}, nil)
	explicit, err := registry.Open(sessions.BuildSessionOpenRequest{SessionID: "explicit", AnchorPID: 42, StartedAtMs: 500})
	if err != nil {
		t.Fatal(err)
	}
	store := &serviceStore{}
	service := NewService(Config{Source: source, Store: store, Sessions: registry, HostID: "host"})
	service.Refresh(context.Background())
	if registry.ActiveCount() != 1 || len(service.passiveXcode) != 0 {
		t.Fatal("passive session duplicated explicit anchor")
	}
	if _, err := registry.Close(explicit.SessionID, sessions.BuildSessionCloseRequest{EndedAtMs: 1000}); err != nil {
		t.Fatal(err)
	}
	service.Refresh(context.Background())
	if registry.ActiveCount() != 1 || len(service.passiveXcode) != 1 {
		t.Fatal("missing passive session")
	}
	source.snapshot = model.Snapshot{SampledAtMs: 2000}
	service.Refresh(context.Background())
	if len(store.builds) != 1 || store.builds[0].DaemonPID != 42 || store.builds[0].PeakMemoryMB == nil || *store.builds[0].PeakMemoryMB != 100 {
		t.Fatalf("derived build=%+v", store.builds)
	}
	summary, err := registry.Get(store.builds[0].BuildID)
	if err != nil || summary == nil || len(summary.Processes) != 1 || summary.Processes[0].Association != sessions.AssociationConfirmed {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}
