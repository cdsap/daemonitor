package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.HostContext
import io.github.cdsap.daemonitor.application.MetricCapability
import io.github.cdsap.daemonitor.application.LifecycleSnapshot
import io.github.cdsap.daemonitor.application.ProcessDiagnostic
import io.github.cdsap.daemonitor.domain.model.Build

/** Detail-panel state for the Live Monitor (U7). Three explicit states resolve the review gap. */
sealed interface DetailState {
    /** Processes present but none selected — show a prompt, not a collapsed/blank panel. */
    data object NoSelection : DetailState

    /** A live process is selected. */
    data class Selected(val process: GradleProcess) : DetailState

    /** The selected process exited; show its last-known snapshot, not a frozen live view. */
    data class Ended(val lastKnown: GradleProcess) : DetailState
}

/** Header summary metrics for the Live Monitor (U7). */
data class LiveSummary(
    val activeProcessCount: Int,
    val totalRssMb: Long,
    val highestMemoryPid: Long?,
    val activeProjectCount: Int,
)

/** Safe poll diagnostic. Exception messages are deliberately excluded because they may contain
 * command lines, paths, or daemon-log content. */
data class PollError(
    val failedAtMs: Long,
    val errorType: String,
)

sealed interface LogTailState {
    data object NoSelection : LogTailState
    data object Loading : LogTailState
    data object NoLog : LogTailState
    data class Available(val lines: List<String>) : LogTailState
    data class Error(val errorType: String) : LogTailState
}

sealed interface RecentBuildsState {
    data object Loading : RecentBuildsState
    data object Unavailable : RecentBuildsState
    data class Loaded(val builds: List<Build>) : RecentBuildsState
}

/** One poll-time sample for the Visual tab memory timeline. */
data class RssTimelineSample(
    val atMs: Long,
    val totalRssMb: Long,
    val byPid: Map<Long, Long> = emptyMap(),
    /** Configured max heap (-Xmx) per PID when recoverable from argv. */
    val heapLimitByPid: Map<Long, Long> = emptyMap(),
    /** Live heap used (Attach/JMX) per PID when the probe succeeds. */
    val heapUsedByPid: Map<Long, Long> = emptyMap(),
    val extendedByPid: Map<Long, ProcessMetricSample> = emptyMap(),
)

/** Historical values that are useful as trends but are intentionally hidden until selected. */
data class ProcessMetricSample(
    val threadCount: Long? = null,
    val readBytes: Long? = null,
    val writeBytes: Long? = null,
    val pageFaults: Long? = null,
    val contextSwitches: Long? = null,
    val openFileDescriptors: Long? = null,
    val metaspaceUsedMb: Long? = null,
    val youngGcCount: Long? = null,
    val oldGcCount: Long? = null,
    /** Rounded process CPU percent; null means unavailable (never stored as a fake zero). */
    val cpuPercent: Long? = null,
    val diskReadBytes: Long? = null,
    val diskWriteBytes: Long? = null,
    /** Process incarnation; zero/unknown cannot establish a counter-rate baseline. */
    val startTimeMs: Long = 0,
    val physicalFootprintBytes: Long? = null,
)

sealed interface ContextState<out T> {
    data object Unavailable : ContextState<Nothing>
    data object Loading : ContextState<Nothing>
    data object Error : ContextState<Nothing>
    data class Loaded<T>(val value: T) : ContextState<T>
}

/** Full immutable state the Live Monitor renders. */
data class LiveUiState(
    val processes: List<GradleProcess> = emptyList(),
    val summary: LiveSummary = LiveSummary(0, 0, null, 0),
    val detail: DetailState = DetailState.NoSelection,
    val host: ContextState<HostContext> = ContextState.Unavailable,
    val capabilities: ContextState<List<MetricCapability>> = ContextState.Unavailable,
    val diagnostics: ContextState<List<ProcessDiagnostic>> = ContextState.Unavailable,
    val lifecycle: ContextState<LifecycleSnapshot> = ContextState.Unavailable,
    val tailState: LogTailState = LogTailState.NoSelection,
    val daemonLog: DaemonLog? = null,
    val recentBuilds: RecentBuildsState = RecentBuildsState.Unavailable,
    val isLoading: Boolean = true,
    val isEmpty: Boolean = true,
    val pollError: PollError? = null,
    val rssTimeline: List<RssTimelineSample> = emptyList(),
) {
    /** A process row whose restricted fields (cwd/project) could not be read (KTD-6). */
    fun isPermissionDegraded(p: GradleProcess): Boolean = p.workingDirectory == null
}
