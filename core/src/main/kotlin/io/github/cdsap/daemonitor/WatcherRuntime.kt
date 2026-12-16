package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.PollMonitoring
import io.github.cdsap.daemonitor.application.MonitoringMode
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.application.BuildWriter
import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.DaemonLogTailResult
import io.github.cdsap.daemonitor.application.ProcessSampleWriter
import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.domain.BuildCorrelator
import io.github.cdsap.daemonitor.domain.model.Build

/**
 * UI-independent collection and persistence runtime shared by desktop and headless launchers.
 *
 * This facade preserves the runtime API used by desktop services while delegating polling to the
 * application-layer [PollMonitoring] use case.
 */
class WatcherRuntime(
    processSource: ProcessSource,
    logSource: DaemonLogSource,
    builds: BuildWriter,
    samples: ProcessSampleWriter,
    aggregator: BuildCorrelator,
    mode: MonitoringMode = MonitoringMode.Local,
    retentionPolicy: RetentionPolicy = RetentionPolicy.DEFAULT,
    retentionDays: () -> Long = { RetentionPolicy.DEFAULT.defaultDays },
    clock: () -> Long = System::currentTimeMillis,
    retainedBuilds: () -> List<Build> = { emptyList() },
) {
    private val monitoring = PollMonitoring(
        processSource = processSource,
        logSource = logSource,
        builds = builds,
        samples = samples,
        aggregator = aggregator,
        mode = mode,
        retentionPolicy = retentionPolicy,
        retentionDays = retentionDays,
        clock = clock,
        retainedBuilds = retainedBuilds,
    )

    private val hostLogs = if (mode == MonitoringMode.HostGradleLogs) aggregator as? io.github.cdsap.daemonitor.domain.BuildAggregator else null

    fun pollOnce(): PollMonitoring.PollResult {
        val result = monitoring.pollOnce()
        val logs = hostLogs ?: return result
        return result.copy(processes = result.processes.map { process ->
            if (process.type != io.github.cdsap.daemonitor.domain.model.ProcessType.GRADLE_DAEMON ||
                process.projectPath != null || result.daemonLogs.none { it.pid == process.pid }
            ) process else process.copy(projectPath = logs.activeProject(process.pid, process.startTimeMs))
        })
    }

    fun tailFor(logs: List<DaemonLog>, pid: Long): DaemonLogTailResult =
        monitoring.tailFor(logs, pid)

    internal fun processForBuilds(logs: List<DaemonLog>, activeDaemonPids: Set<Long>): Boolean =
        monitoring.processForBuilds(logs, activeDaemonPids)
}
