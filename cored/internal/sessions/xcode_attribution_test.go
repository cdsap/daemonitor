package sessions

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestXcodeConcurrentProjectEvidence(t *testing.T) {
	for _, mode := range []string{"explicit", "passive"} {
		t.Run(mode, func(t *testing.T) {
			a := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
				SessionID: "a", Ecosystem: "xcode", Mode: mode, RootProjectPath: "/work/App A",
				CommandLine: `xcodebuild -workspace "App A.xcworkspace" -derivedDataPath "/tmp/DD A"`,
				AnchorPID:   10, AnchorStartTimeMs: 100, StartedAtMs: 100,
			}}
			b := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
				SessionID: "b", Ecosystem: "xcode", Mode: mode, RootProjectPath: "/work/App B",
				CommandLine: `xcodebuild -project "App B.xcodeproj" -derivedDataPath "/tmp/DD A-other"`,
				AnchorPID:   20, AnchorStartTimeMs: 100, StartedAtMs: 100,
			}}
			raw := []model.Process{
				{PID: 10, StartTimeMs: 100, SampledAtMs: 300, Type: "XCODE_BUILD"},
				{PID: 20, StartTimeMs: 100, SampledAtMs: 300, Type: "XCODE_BUILD"},
				{PID: 11, ParentPID: 10, StartTimeMs: 150, SampledAtMs: 300, Type: "XCODE_COMPILER"},
				{PID: 12, ParentPID: 1, StartTimeMs: 150, SampledAtMs: 300, Type: "XCODE_COMPILER", CommandLine: `swiftc -o "/tmp/DD A/Build/output"`},
				{PID: 22, ParentPID: 1, StartTimeMs: 150, SampledAtMs: 300, Type: "XCODE_COMPILER", CommandLine: `swiftc -o "/tmp/DD A-other/Build/output"`},
				{PID: 30, ParentPID: 1, StartTimeMs: 50, SampledAtMs: 300, Type: "XCODE_BUILD_SERVICE", CommandLine: `service "/tmp/DD A"`},
				{PID: 31, ParentPID: 30, StartTimeMs: 160, SampledAtMs: 300, Type: "XCODE_COMPILER"},
				{PID: 32, ParentPID: 1, StartTimeMs: 160, SampledAtMs: 300, Type: "XCODE_COMPILER"},
			}
			summary := summarizeBuildSession(a, 400, BuildSessionCloseRequest{}, true, raw, []*BuildSession{a, b}, nil)
			want := map[int32]string{10: AssociationConfirmed, 11: AssociationConfirmed, 12: AssociationConfirmed, 30: AssociationAmbiguous, 31: AssociationAmbiguous, 32: AssociationAmbiguous}
			if len(summary.Processes) != len(want) {
				t.Fatalf("processes=%+v", summary.Processes)
			}
			for _, p := range summary.Processes {
				if p.Association != want[p.PID] {
					t.Errorf("pid=%d association=%s want=%s", p.PID, p.Association, want[p.PID])
				}
			}
			// Sharing a derived-data directory is not evidence of a unique invocation.
			b.CommandLine = a.CommandLine
			summary = summarizeBuildSession(a, 400, BuildSessionCloseRequest{}, true, raw, []*BuildSession{a, b}, nil)
			for _, p := range summary.Processes {
				if p.PID == 12 && p.Association != AssociationAmbiguous {
					t.Errorf("shared derived-data confirmed orphan: %+v", p)
				}
			}
		})
	}
}

func TestXcodeRelativeDerivedDataDoesNotConfirmOrphan(t *testing.T) {
	// Session metadata does not retain the invocation cwd. A relative path
	// cannot distinguish matching names in different working directories.
	s := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "relative", Ecosystem: "xcode", CommandLine: "xcodebuild -derivedDataPath BuildCache", StartedAtMs: 100,
	}}
	summary := summarizeBuildSession(s, 400, BuildSessionCloseRequest{}, true, []model.Process{
		{PID: 10, ParentPID: 1, StartTimeMs: 200, SampledAtMs: 300, Type: "XCODE_COMPILER", CommandLine: "swiftc -o BuildCache/output"},
	}, nil, nil)
	if len(summary.Processes) != 1 || summary.Processes[0].Association != AssociationAmbiguous {
		t.Fatalf("relative path confirmed an orphan: %+v", summary.Processes)
	}
}

func TestGenericSessionKeepsXcodeChildAlsoObservedPassively(t *testing.T) {
	parent := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "mixed", Ecosystem: "generic", AnchorPID: 10, AnchorStartTimeMs: 100, StartedAtMs: 100,
	}}
	passive := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "passive", Ecosystem: "xcode", StartedAtMs: 150,
		CommandLine: "xcodebuild -derivedDataPath /work/derived",
	}}
	summary := summarizeBuildSession(parent, 400, BuildSessionCloseRequest{}, false, []model.Process{
		{PID: 10, StartTimeMs: 100, SampledAtMs: 300, Type: "GENERIC_TOOL"},
		{PID: 11, ParentPID: 10, StartTimeMs: 150, SampledAtMs: 300, Type: "XCODE_BUILD", CommandLine: "xcodebuild -derivedDataPath /work/derived"},
	}, []*BuildSession{parent, passive}, nil)
	if len(summary.Processes) != 2 || summary.Processes[1].PID != 11 || summary.Processes[1].Association != AssociationConfirmed {
		t.Fatalf("generic observation lost its confirmed Xcode child: %+v", summary.Processes)
	}
}

func TestOtherDerivedDataPathsAreDistinctAndSameEcosystem(t *testing.T) {
	target := &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "target", Ecosystem: "xcode", StartedAtMs: 100,
	}}
	var neighbors []*BuildSession
	for i := 0; i < 1000; i++ {
		neighbors = append(neighbors, &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
			SessionID: "sibling", Ecosystem: "xcode", StartedAtMs: 200,
			CommandLine: "xcodebuild -derivedDataPath /work/sibling",
		}})
	}
	neighbors = append(neighbors, &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
		SessionID: "generic", Ecosystem: "generic", StartedAtMs: 200,
		CommandLine: "wrapper -derivedDataPath /work/unrelated",
	}})
	paths := otherDerivedDataPaths(target, 400, "", neighbors)
	if len(paths) != 1 || paths[0] != "/work/sibling" {
		t.Fatalf("wanted one distinct same-ecosystem path, got %d paths", len(paths))
	}
}
