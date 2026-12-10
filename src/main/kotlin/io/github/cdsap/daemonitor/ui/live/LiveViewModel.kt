package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.application.DaemonLogTailResult
import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.HostContext
import io.github.cdsap.daemonitor.application.MetricCapability
import io.github.cdsap.daemonitor.application.LifecycleSnapshot
import io.github.cdsap.daemonitor.application.ProcessDiagnostic
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessResourceAggregator
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Build
import kotlin.math.roundToLong
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * Holds and transitions Live Monitor state (U7). Framework-light (no Compose dependency) so the
 * selection/summary logic is unit-testable. The poll loop in [io.github.cdsap.daemonitor.WatcherService]
 * calls [onPoll]; the UI collects [state].
 */
class LiveViewModel(
    private val clockMs: () -> Long = { System.currentTimeMillis() },
    private val timelineCapacity: Int = DEFAULT_TIMELINE_CAPACITY,
) {
    private var selectionVersion = 0L
    private val _state = MutableStateFlow(LiveUiState())
    val state: StateFlow<LiveUiState> = _state.asStateFlow()
    private var daemonLogs = emptyList<DaemonLog>()

    /** Apply a fresh poll result. Handles the selected→ended transition when a PID disappears. */
    fun onPoll(processes: List<GradleProcess>, tailForSelected: DaemonLogTailResult? = null, daemonLogs: List<DaemonLog> = emptyList()) {
        this.daemonLogs = daemonLogs
        val current = _state.value
        val detail = nextDetail(current.detail, processes)
        val aggregated = ProcessResourceAggregator.aggregate(processes)
        val sample = RssTimelineSample(
            atMs = clockMs(),
            totalRssMb = aggregated.totalRssMb,
            byPid = processes.associate { it.pid to it.rssMemoryMb },
            heapLimitByPid = processes.mapNotNull { process ->
                process.maxHeapMb?.let { heapMb -> process.pid to heapMb }
            }.toMap(),
            heapUsedByPid = processes.mapNotNull { process ->
                process.liveHeap?.takeIf { it.available }?.usedMb?.let { used -> process.pid to used }
            }.toMap(),
            extendedByPid = processes.associate { process ->
                process.pid to ProcessMetricSample(
                    threadCount = process.threadCount,
                    readBytes = process.readBytes,
                    diskReadBytes = process.diskReadBytes,
                    diskWriteBytes = process.diskWriteBytes,
                    physicalFootprintBytes = process.physicalFootprintBytes,
                    startTimeMs = process.startTimeMs,
                    writeBytes = process.writeBytes,
                    pageFaults = listOfNotNull(process.minorPageFaults, process.majorPageFaults).sum().takeIf { process.minorPageFaults != null || process.majorPageFaults != null },
                    contextSwitches = listOfNotNull(process.voluntaryContextSwitches, process.involuntaryContextSwitches).sum().takeIf { process.voluntaryContextSwitches != null || process.involuntaryContextSwitches != null },
                    openFileDescriptors = process.openFileDescriptors,
                    metaspaceUsedMb = process.metaspaceUsedMb,
                    youngGcCount = process.youngGcCount,
                    oldGcCount = process.oldGcCount,
                    cpuPercent = process.cpuPercent?.roundToLong(),
                )
            }.filterValues { it.copy(startTimeMs = 0) != ProcessMetricSample() },
        )
        val nextTailState = when {
            // Keep a completed tail for an ended process; drop in-flight Loading so the panel
            // cannot stick on "Loading…" after the async select fetch is ignored for Ended.
            detail is DetailState.Ended -> when (current.tailState) {
                LogTailState.Loading -> LogTailState.NoLog
                else -> current.tailState
            }
            detail is DetailState.NoSelection -> LogTailState.NoSelection
            tailForSelected != null -> tailForSelected.toUiState()
            else -> current.tailState
        }
        _state.value = current.copy(
            processes = processes,
            summary = summarize(processes),
            detail = detail,
            host = if (detail is DetailState.Ended && current.host == ContextState.Loading) ContextState.Unavailable else current.host,
            capabilities = if (detail is DetailState.Ended && current.capabilities == ContextState.Loading) ContextState.Unavailable else current.capabilities,
            diagnostics = if (detail is DetailState.Ended && current.diagnostics == ContextState.Loading) ContextState.Unavailable else current.diagnostics,
            lifecycle = if (detail is DetailState.Ended && current.lifecycle == ContextState.Loading) ContextState.Unavailable else current.lifecycle,
            daemonLog = when (detail) {
                is DetailState.Selected -> logFor(detail.process)
                is DetailState.Ended -> current.daemonLog
                DetailState.NoSelection -> null
            },
            recentBuilds = if (detail is DetailState.Ended && current.recentBuilds == RecentBuildsState.Loading) RecentBuildsState.Unavailable else current.recentBuilds,
            tailState = nextTailState,
            isLoading = false,
            isEmpty = processes.isEmpty(),
            pollError = null,
            rssTimeline = (current.rssTimeline + sample).takeLast(timelineCapacity),
        )
    }

    /** Mark the current data stale while retaining the last successful snapshot. */
    fun onPollFailure(failedAtMs: Long, errorType: String) {
        _state.value = _state.value.copy(pollError = PollError(failedAtMs, errorType))
    }

    fun select(pid: Long, contextAvailable: Boolean = false, includeLocalResources: Boolean = true): Long? {
        val process = _state.value.processes.firstOrNull { it.pid == pid } ?: return null
        selectionVersion++
        _state.value = _state.value.copy(
            detail = DetailState.Selected(process),
            host = if (contextAvailable) ContextState.Loading else ContextState.Unavailable,
            capabilities = if (contextAvailable) ContextState.Loading else ContextState.Unavailable,
            diagnostics = if (contextAvailable) ContextState.Loading else ContextState.Unavailable,
            lifecycle = if (contextAvailable) ContextState.Loading else ContextState.Unavailable,
            daemonLog = if (includeLocalResources) logFor(process) else null,
            recentBuilds = if (includeLocalResources) RecentBuildsState.Loading else RecentBuildsState.Unavailable,
            tailState = if (includeLocalResources) LogTailState.Loading else LogTailState.NoLog,
        )
        return selectionVersion
    }

    fun onTail(pid: Long, result: DaemonLogTailResult) {
        val detail = _state.value.detail
        if (detail !is DetailState.Selected || detail.process.pid != pid) return
        val tailState = result.toUiState()
        _state.value = _state.value.copy(
            tailState = tailState,
        )
    }

    fun selectionToken(): Long = selectionVersion

    fun isContextSelection(generation: Long): Boolean =
        generation == selectionVersion && _state.value.detail is DetailState.Selected

    fun onHost(generation: Long, result: ContextState<HostContext>) {
        if (generation == selectionVersion && _state.value.detail is DetailState.Selected) {
            _state.value = _state.value.copy(host = result)
        }
    }

    fun onCapabilities(generation: Long, result: ContextState<List<MetricCapability>>) {
        if (generation == selectionVersion && _state.value.detail is DetailState.Selected) {
            _state.value = _state.value.copy(capabilities = result)
        }
    }

    fun onDiagnostics(generation: Long, result: ContextState<List<ProcessDiagnostic>>) {
        if (generation == selectionVersion && _state.value.detail is DetailState.Selected) {
            _state.value = _state.value.copy(diagnostics = result)
        }
    }

    fun onLifecycle(generation: Long, result: ContextState<LifecycleSnapshot>) {
        if (generation == selectionVersion && _state.value.detail is DetailState.Selected) {
            _state.value = _state.value.copy(lifecycle = result)
        }
    }

    fun onRecentBuilds(token: Long, process: GradleProcess, builds: List<Build>?) {
        val detail = _state.value.detail
        if (token != selectionVersion || detail !is DetailState.Selected ||
            detail.process.pid != process.pid || detail.process.startTimeMs != process.startTimeMs) return
        _state.value = _state.value.copy(recentBuilds = builds?.let { RecentBuildsState.Loaded(it) } ?: RecentBuildsState.Unavailable)
    }

    /** Invalidate selection tokens and all cached peer data together. */
    fun onConnectionInvalidated() {
        selectionVersion++
        daemonLogs = emptyList()
        _state.value = LiveUiState(isLoading = false)
    }

    fun clearSelection() {
        selectionVersion++
        _state.value = _state.value.copy(
            detail = DetailState.NoSelection,
            host = ContextState.Unavailable,
            capabilities = ContextState.Unavailable,
            diagnostics = ContextState.Unavailable,
            lifecycle = ContextState.Unavailable,
            daemonLog = null,
            recentBuilds = RecentBuildsState.Unavailable,
            tailState = LogTailState.NoSelection,
        )
    }

    private fun DaemonLogTailResult.toUiState(): LogTailState = when (this) {
        DaemonLogTailResult.NoLog -> LogTailState.NoLog
        is DaemonLogTailResult.Lines -> LogTailState.Available(lines)
        is DaemonLogTailResult.Error -> LogTailState.Error(errorType)
    }

    private fun logFor(process: GradleProcess): DaemonLog? = when (process.type) {
        ProcessType.GRADLE_DAEMON ->
            daemonLogs.firstOrNull { it.pid == process.pid && !it.tool.equals("bazel", ignoreCase = true) }
        ProcessType.BAZEL_SERVER ->
            daemonLogs.filter { it.pid == process.pid }
                .minByOrNull { if (it.source == "command.log") 0 else 1 }
        else -> null
    }

    private fun nextDetail(current: DetailState, processes: List<GradleProcess>): DetailState =
        when (current) {
            is DetailState.NoSelection -> DetailState.NoSelection
            is DetailState.Selected -> {
                val live = processes.firstOrNull { it.pid == current.process.pid }
                if (live != null && live.startTimeMs == current.process.startTimeMs) DetailState.Selected(live) else DetailState.Ended(current.process)
            }
            is DetailState.Ended -> current
        }

    private fun summarize(processes: List<GradleProcess>): LiveSummary {
        val highest = processes.maxByOrNull { it.rssMemoryMb }
        val aggregated = ProcessResourceAggregator.aggregate(processes)
        return LiveSummary(
            activeProcessCount = aggregated.processCount,
            totalRssMb = aggregated.totalRssMb,
            highestMemoryPid = highest?.pid,
            activeProjectCount = processes.mapNotNull { it.projectPath }.distinct().size,
        )
    }

    companion object {
        const val DEFAULT_TIMELINE_CAPACITY = 90
    }
}
