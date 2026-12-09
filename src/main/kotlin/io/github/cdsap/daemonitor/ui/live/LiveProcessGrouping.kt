package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType

/** A row in the optional grouped process view. [targetPid] always points at a real snapshot. */
internal data class LiveProcessRow(
    val process: GradleProcess,
    val targetPid: Long = process.pid,
    val depth: Int = 0,
    val isGroupRoot: Boolean = false,
    val groupChildCount: Int = 0,
)

private fun ProcessType.isHierarchyRoot(): Boolean =
    this == ProcessType.GRADLE_DAEMON ||
        this == ProcessType.BAZEL_SERVER ||
        this == ProcessType.XCODE_BUILD_SERVICE ||
        this == ProcessType.XCODE_BUILD

/**
 * Builds the desktop equivalent of the TUI's grouped view.
 *
 * Hierarchy-root rows include the RSS and CPU of all descendants present in the current
 * snapshot. Xcode roots also sum available physical footprints; child rows retain their own
 * measurements and remain selectable through their original PIDs.
 * Processes with no hierarchy-root ancestor remain ordinary rows.
 */
internal fun groupedLiveProcessRows(processes: List<GradleProcess>): List<LiveProcessRow> {
    val byPid = processes.associateBy { it.pid }
    val childrenByParent = processes.groupBy { child ->
        val owner = byPid[child.ownerPid]
        val ownerStart = child.ownerStartTimeMs
        val parent = byPid[child.parentPid]
        val invalidParent = parent != null && (
            (child.type.name.startsWith("XCODE_") && (parent.startTimeMs <= 0 || child.startTimeMs <= 0)) ||
            (parent.startTimeMs > 0 && child.startTimeMs > 0 && parent.startTimeMs > child.startTimeMs) ||
                (parent.type == ProcessType.BAZEL_SERVER && child.ownerPid == parent.pid &&
                    ownerStart != null && ownerStart != parent.startTimeMs)
            )
        if (child.parentPid !in byPid && owner?.type == ProcessType.BAZEL_SERVER &&
            child.pid != owner.pid && ownerStart != null &&
            ownerStart > 0 && ownerStart == owner.startTimeMs &&
            child.startTimeMs >= owner.startTimeMs
        ) owner.pid else if (invalidParent) null else child.parentPid
    }
    val groupedPids = mutableSetOf<Long>()
    val groupedRoots = mutableSetOf<Long>()
    val rows = mutableListOf<LiveProcessRow>()

    fun descendants(rootPid: Long): List<Pair<GradleProcess, Int>> {
        val result = mutableListOf<Pair<GradleProcess, Int>>()
        val visited = mutableSetOf<Long>()

        fun visit(parentPid: Long, depth: Int) {
            childrenByParent[parentPid]
                .orEmpty()
                .asSequence()
                .filter { it.pid !in visited && !it.type.isHierarchyRoot() }
                .sortedBy { it.pid }
                .forEach { child ->
                    visited += child.pid
                    result += child to depth
                    visit(child.pid, depth + 1)
                }
        }

        visit(rootPid, 1)
        return result
    }

    processes.filter { it.type.isHierarchyRoot() }.forEach { root ->
        val children = descendants(root.pid)
        if (children.isEmpty()) return@forEach

        groupedRoots += root.pid
        groupedPids += children.map { it.first.pid }
        val cpuValues = listOfNotNull(root.cpuPercent) + children.mapNotNull { it.first.cpuPercent }
        val footprint = if (root.type == ProcessType.XCODE_BUILD_SERVICE || root.type == ProcessType.XCODE_BUILD) {
            val values = listOfNotNull(root.physicalFootprintBytes) + children.mapNotNull { it.first.physicalFootprintBytes }
            values.takeIf { it.isNotEmpty() }?.sum()
        } else {
            root.physicalFootprintBytes
        }
        val aggregate = root.copy(
            rssMemoryMb = root.subtreeRssMemoryMb ?: (root.rssMemoryMb + children.sumOf { it.first.rssMemoryMb }),
            cpuPercent = if (root.subtreeRssMemoryMb != null) root.subtreeCpuPercent
                else cpuValues.takeIf { it.isNotEmpty() }?.sum(),
            physicalFootprintBytes = footprint,
        )
        rows += LiveProcessRow(
            process = aggregate,
            targetPid = root.pid,
            isGroupRoot = true,
            groupChildCount = children.size,
        )
        rows += children.map { (child, depth) ->
            LiveProcessRow(process = child, targetPid = child.pid, depth = depth)
        }
    }

    rows += processes
        .filter { it.pid !in groupedPids && it.pid !in groupedRoots }
        .map { p ->
            val display = if (p.type == ProcessType.BAZEL_SERVER && p.subtreeRssMemoryMb != null) {
                p.copy(rssMemoryMb = p.subtreeRssMemoryMb!!, cpuPercent = p.subtreeCpuPercent)
            } else {
                p
            }
            LiveProcessRow(process = display, targetPid = p.pid)
        }
    return rows
}
