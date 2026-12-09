package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.domain.model.BuildSystem
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessResourceAggregator
import io.github.cdsap.daemonitor.domain.model.ResourceSummary
import io.github.cdsap.daemonitor.domain.model.RuntimeComposition

enum class SectionColumnPolicy {
    JVM_WIDE,
    JVM_COMPACT,
    NATIVE,
    MIXED,
}

enum class LiveSortField(val label: String) {
    RSS("RSS"),
    FOOTPRINT("Footprint"),
    CPU("CPU"),
    PID("PID"),
    TYPE("Type"),
    HEAP("Heap"),
    UPTIME("Uptime"),
}

internal data class BuildSystemSection(
    val buildSystem: BuildSystem,
    val title: String,
    val processes: List<GradleProcess>,
    val rows: List<LiveProcessRow>,
    val runtimeComposition: RuntimeComposition,
    val columnPolicy: SectionColumnPolicy,
    val summary: ResourceSummary,
    val collapsed: Boolean,
)

/**
 * Partitions processes into vertically stacked build-system sections in deterministic
 * [BuildSystem.DISPLAY_ORDER], omitting empty sections. Each section computes its own
 * runtime-aware column policy, double-count-free [ResourceSummary], and within-section
 * sorting without separating hierarchy children from their owning root.
 */
internal fun buildProcessSections(
    processes: List<GradleProcess>,
    groupedView: Boolean,
    collapsedSections: Set<BuildSystem> = emptySet(),
    sortField: LiveSortField? = null,
    sortDescending: Boolean = true,
    isWide: Boolean = true,
): List<BuildSystemSection> {
    if (processes.isEmpty()) return emptyList()
    val byBuildSystem = processes.groupBy { it.buildSystem }
    return BuildSystem.DISPLAY_ORDER.mapNotNull { buildSystem ->
        val sectionProcesses = byBuildSystem[buildSystem].orEmpty()
        if (sectionProcesses.isEmpty()) return@mapNotNull null

        val composition = RuntimeComposition.of(sectionProcesses)
        val policy = columnPolicyFor(buildSystem, composition, sectionProcesses, isWide)
        val effectiveSort = effectiveSortField(sortField, policy)
        val sortedProcesses = if (effectiveSort != null) {
            sortSectionProcesses(sectionProcesses, effectiveSort, sortDescending)
        } else {
            sectionProcesses
        }

        val rows = if (groupedView) {
            groupedLiveProcessRows(sortedProcesses)
        } else {
            sortedProcesses.map { LiveProcessRow(it) }
        }

        BuildSystemSection(
            buildSystem = buildSystem,
            title = buildSystem.displayName(),
            processes = sectionProcesses,
            rows = rows,
            runtimeComposition = composition,
            columnPolicy = policy,
            summary = ProcessResourceAggregator.aggregate(sectionProcesses),
            collapsed = buildSystem in collapsedSections,
        )
    }
}

fun columnPolicyFor(composition: RuntimeComposition, isWide: Boolean): SectionColumnPolicy = when (composition) {
    RuntimeComposition.JVM_ONLY -> if (isWide) SectionColumnPolicy.JVM_WIDE else SectionColumnPolicy.JVM_COMPACT
    RuntimeComposition.NATIVE_ONLY -> SectionColumnPolicy.NATIVE
    RuntimeComposition.MIXED, RuntimeComposition.UNKNOWN_ONLY, RuntimeComposition.EMPTY -> SectionColumnPolicy.MIXED
}

private fun columnPolicyFor(
    buildSystem: BuildSystem,
    composition: RuntimeComposition,
    processes: List<GradleProcess>,
    isWide: Boolean,
): SectionColumnPolicy {
    if (buildSystem == BuildSystem.GRADLE &&
        processes.any { it.isJvm } &&
        processes.none { it.runtime == io.github.cdsap.daemonitor.domain.model.ProcessRuntime.NATIVE }
    ) {
        return if (isWide) SectionColumnPolicy.JVM_WIDE else SectionColumnPolicy.JVM_COMPACT
    }
    return columnPolicyFor(composition, isWide)
}

internal fun nextLiveSortField(current: LiveSortField, includeHeap: Boolean): LiveSortField {
    val order = if (includeHeap) {
        LiveSortField.entries
    } else {
        LiveSortField.entries.filter { it != LiveSortField.HEAP }
    }
    val index = order.indexOf(current).let { if (it < 0) 0 else it }
    return order[(index + 1) % order.size]
}

private fun effectiveSortField(field: LiveSortField?, policy: SectionColumnPolicy): LiveSortField? {
    if (field == null) return null
    if (field == LiveSortField.HEAP && (policy == SectionColumnPolicy.NATIVE || policy == SectionColumnPolicy.MIXED)) {
        return LiveSortField.RSS
    }
    return field
}

private fun sortSectionProcesses(
    processes: List<GradleProcess>,
    field: LiveSortField,
    descending: Boolean,
): List<GradleProcess> {
    val comparator = Comparator<GradleProcess> { a, b ->
        val cmp = when (field) {
            LiveSortField.RSS -> a.rssMemoryMb.compareTo(b.rssMemoryMb)
            LiveSortField.FOOTPRINT -> compareMissingLow(a.physicalFootprintBytes, b.physicalFootprintBytes)
            LiveSortField.CPU -> (a.cpuPercent ?: -1.0).compareTo(b.cpuPercent ?: -1.0)
            LiveSortField.PID -> a.pid.compareTo(b.pid)
            LiveSortField.TYPE -> a.type.name.compareTo(b.type.name)
            LiveSortField.HEAP -> (a.liveHeap?.takeIf { it.available }?.usedMb ?: -1L)
                .compareTo(b.liveHeap?.takeIf { it.available }?.usedMb ?: -1L)
            LiveSortField.UPTIME -> b.startTimeMs.compareTo(a.startTimeMs) // older startTime = longer uptime
        }
        val ordered = if (descending) -cmp else cmp
        if (ordered != 0) ordered else a.pid.compareTo(b.pid)
    }
    return processes.sortedWith(comparator)
}

private fun compareMissingLow(a: Long?, b: Long?): Int = when {
    a == null && b == null -> 0
    a == null -> -1
    b == null -> 1
    else -> a.compareTo(b)
}
