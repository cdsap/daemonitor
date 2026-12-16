package poll

import (
	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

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

// Only attribute tools with a live xcodebuild in the same snapshot. A shared
// build service or a standalone swiftc invocation alone cannot name a project.
func applyXcodeProjects(out []model.Process, nodes map[int32]processNode) {
	builds := make(map[int32]*model.Process)
	for i := range out {
		if out[i].Type == classification.TypeXcodeBuild {
			builds[out[i].PID] = &out[i]
		}
	}
	if len(builds) == 0 {
		return
	}
	for i := range out {
		p := &out[i]
		if p.ProjectPath != nil || (p.Type != classification.TypeXcodeCompiler && p.Type != classification.TypeXcodeTool && p.Type != classification.TypeXcodeBuildService) {
			continue
		}
		child := nodes[p.PID]
		if child.start <= 0 || child.start != p.StartTimeMs || child.parent != p.ParentPID {
			continue
		}
		visited := map[int32]bool{p.PID: true}
		for depth := 0; depth < maxBazelAncestryDepth; depth++ {
			id := child.parent
			parent, ok := nodes[id]
			if id <= 1 || visited[id] || !ok || parent.start <= 0 || parent.start > child.start {
				break
			}
			if parent.kind == classification.TypeXcodeBuild {
				if build := builds[id]; build != nil && build.StartTimeMs == parent.start {
					p.ProjectPath = build.ProjectPath
				}
				break
			}
			visited[id] = true
			child = parent
		}
	}
}
