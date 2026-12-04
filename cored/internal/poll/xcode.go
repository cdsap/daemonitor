package poll

import "github.com/cdsap/daemonitor/cored/internal/classification"

// xcodeAnchorAncestor walks this poll's Pass 0 OS ancestry map to verify whether
// pid descends from an active XCODE_BUILD_SERVICE or XCODE_BUILD incarnation.
func xcodeAnchorAncestor(pid int32, nodes map[int32]processNode) bool {
	child, ok := nodes[pid]
	if !ok || child.start <= 0 {
		return false
	}
	visited := map[int32]bool{pid: true}
	for depth := 0; depth < maxBazelAncestryDepth; depth++ {
		parentPID := child.parent
		if parentPID <= 1 || visited[parentPID] {
			return false
		}
		parent, ok := nodes[parentPID]
		if !ok {
			return false
		}
		if parent.start <= 0 || parent.start > child.start {
			return false
		}
		if classification.IsXcodeAnchor(parent.kind) {
			return true
		}
		visited[parentPID] = true
		child = parent
	}
	return false
}
