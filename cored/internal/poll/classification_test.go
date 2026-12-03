package poll

import "testing"

func TestAncestryHelpersRespectPIDReuseAndBoundaries(t *testing.T) {
	nodes := map[int32]processNode{
		10: {parent: 1, start: 1000, kind: "GRADLE_DAEMON"},
		11: {parent: 10, start: 1200, kind: "KOTLIN_DAEMON"},
		// PID reuse: parent started AFTER child
		12: {parent: 10, start: 900, kind: "KOTLIN_DAEMON"},
		// Amper root + child
		20: {parent: 1, start: 1000, kind: "KOTLIN_TOOLCHAIN"},
		21: {parent: 20, start: 1100, kind: "KOTLIN_DAEMON"},
		// Bazel server under Gradle wrapper must stop Gradle ancestry walk
		30: {parent: 10, start: 1100, kind: "BAZEL_SERVER"},
		31: {parent: 30, start: 1200, kind: "KOTLIN_DAEMON"},
	}

	if !gradleAnchorAncestor(11, nodes) {
		t.Error("expected PID 11 to have Gradle ancestor")
	}
	if gradleAnchorAncestor(12, nodes) {
		t.Error("expected PID-reused child 12 to reject Gradle ancestor")
	}
	if !amperAnchorAncestor(21, nodes) {
		t.Error("expected PID 21 to have Amper ancestor")
	}
	if gradleAnchorAncestor(31, nodes) {
		t.Error("expected BAZEL_SERVER boundary to stop Gradle ancestor walk for PID 31")
	}
	if bazelOwner(31, nodes) != 30 {
		t.Errorf("expected bazelOwner(31) = 30, got %d", bazelOwner(31, nodes))
	}
}
