package model

// ResourceSummary holds double-count-free aggregate metrics for a set of processes
// (either one build system section or an entire snapshot).
type ResourceSummary struct {
	ProcessCount        int
	TotalRSSMB          int64
	TotalCPU            *float64
	TotalFootprintBytes *int64
}

type procIdentity struct {
	pid   int32
	start int64
}

// AggregateResources computes consistent process count, total RSS, and aggregate CPU
// across a slice of processes without double-counting Bazel subtree totals and their
// visible owned descendants, and without depending on Flat vs Grouped presentation,
// sorting, or section/hierarchy collapse state.
//
// Policy:
//  1. Deduplicate processes by (pid, start_time_ms).
//  2. ProcessCount is the number of unique observed processes.
//  3. For any BAZEL_SERVER carrying SubtreeRSSMemoryMB, its subtree RSS/CPU represents
//     the server plus all its visible and hidden descendants; visible processes in the
//     same slice whose validated OwnerPID (+ OwnerStartTimeMs) points to that server
//     are excluded from the RSS/CPU sum so they are never counted twice.
//  4. All other processes contribute their own RSSMemoryMB and CPUPercent.
func AggregateResources(processes []Process) ResourceSummary {
	if len(processes) == 0 {
		return ResourceSummary{}
	}

	unique := make([]Process, 0, len(processes))
	seen := make(map[procIdentity]struct{}, len(processes))
	bazelSubtreeOwners := make(map[int32]int64)

	for _, p := range processes {
		id := procIdentity{pid: p.PID, start: p.StartTimeMs}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, p)
		if p.Type == "BAZEL_SERVER" && p.SubtreeRSSMemoryMB != nil {
			bazelSubtreeOwners[p.PID] = p.StartTimeMs
		}
	}

	var totalRSS int64
	var totalCPU float64
	hasCPU := false
	var totalFootprint int64
	hasFootprint := false
	for _, p := range unique {
		if p.PhysicalFootprintBytes != nil {
			totalFootprint += *p.PhysicalFootprintBytes
			hasFootprint = true
		}
	}

	for _, p := range unique {
		if p.Type == "BAZEL_SERVER" && p.SubtreeRSSMemoryMB != nil {
			totalRSS += *p.SubtreeRSSMemoryMB
			if p.SubtreeCPUPercent != nil {
				totalCPU += *p.SubtreeCPUPercent
				hasCPU = true
			}
			continue
		}
		if p.OwnerPID != 0 {
			if ownerStart, ok := bazelSubtreeOwners[p.OwnerPID]; ok {
				if p.OwnerStartTimeMs == 0 || ownerStart == 0 || p.OwnerStartTimeMs == ownerStart {
					continue
				}
			}
		}
		totalRSS += p.RSSMemoryMB
		if p.CPUPercent != nil {
			totalCPU += *p.CPUPercent
			hasCPU = true
		}
	}

	summary := ResourceSummary{
		ProcessCount: len(unique),
		TotalRSSMB:   totalRSS,
	}
	if hasCPU {
		cpu := totalCPU
		summary.TotalCPU = &cpu
	}
	if hasFootprint {
		footprint := totalFootprint
		summary.TotalFootprintBytes = &footprint
	}
	return summary
}

// RuntimeComposition describes the runtime mix of a set of processes for column selection.
type RuntimeComposition int

const (
	RuntimeCompositionEmpty RuntimeComposition = iota
	RuntimeCompositionJVMOnly
	RuntimeCompositionNativeOnly
	RuntimeCompositionMixed
	RuntimeCompositionUnknownOnly
)

// ClassifyRuntimeComposition inspects the effective runtimes of processes to drive
// per-section column layout policies.
func ClassifyRuntimeComposition(processes []Process) RuntimeComposition {
	if len(processes) == 0 {
		return RuntimeCompositionEmpty
	}
	hasJVM := false
	hasNative := false
	hasUnknown := false
	for _, p := range processes {
		switch p.EffectiveRuntime() {
		case RuntimeJVM:
			hasJVM = true
		case RuntimeNative:
			hasNative = true
		default:
			hasUnknown = true
		}
	}
	switch {
	case hasJVM && !hasNative && !hasUnknown:
		return RuntimeCompositionJVMOnly
	case hasNative && !hasJVM && !hasUnknown:
		return RuntimeCompositionNativeOnly
	case hasUnknown && !hasJVM && !hasNative:
		return RuntimeCompositionUnknownOnly
	default:
		return RuntimeCompositionMixed
	}
}
