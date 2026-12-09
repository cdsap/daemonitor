package io.github.cdsap.daemonitor.ui.history

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import io.github.cdsap.daemonitor.domain.formatCompactBytes
import io.github.cdsap.daemonitor.domain.model.BuildSessionProcess
import io.github.cdsap.daemonitor.domain.model.BuildSessionSummary
import io.github.cdsap.daemonitor.ui.common.DetailRow
import io.github.cdsap.daemonitor.ui.common.DetailSection
import java.util.Locale

@Composable
internal fun XcodeSessionDetails(summary: BuildSessionSummary?, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth().verticalScroll(rememberScrollState()).testTag("xcode-session-details")) {
        if (summary == null) {
            DetailRow("Session rollup", "unavailable (not retained)")
            return@Column
        }
        DetailRow("Session ID", summary.sessionId)
        DetailRow("Coverage", "Observed samples only; short-lived processes may be missed. Counter coverage counts processes with a retained value, not completeness over time. Missing counters are unavailable, not zero.")
        if (summary.concurrentOverlap) {
            DetailRow("Attribution", "Concurrent build overlap; inferred or ambiguous processes may include shared work.")
        }
        DetailSection("Observed processes")
        if (summary.processes.isEmpty()) {
            DetailRow("Processes", if (summary.observedProcessCount == 0L) "not sampled" else "details unavailable")
        }
        summary.processes.forEach { p ->
            DetailSection("${p.type} · PID ${p.pid} · start ${p.startTimeMs?.takeIf { it > 0 } ?: "unknown"}")
            DetailRow("Association", p.association)
            DetailRow("Samples", p.sampleCount?.toString() ?: "unavailable")
            val unsampled = p.sampleCount == 0L
            SessionMetrics(p.peakRssMb, p.peakFootprintBytes, p.cpuSeconds, p.diskReadBytes, p.diskWriteBytes, unsampled)
            p.notes?.takeIf { it.isNotBlank() }?.let { DetailRow("Notes", it) }
        }
        DetailSection("Session rollup")
        DetailRow("Memory scope", "Peak observed at one sample tick across session processes; not host memory or the sum of individual process peaks.")
        val unsampled = summary.observedProcessCount == 0L
        DetailRow("Observed processes", summary.observedProcessCount?.toString() ?: "unavailable")
        DetailRow("Max observed parallelism", if (unsampled) "not sampled" else summary.maxParallelism?.toString() ?: "unavailable")
        SessionMetrics(summary.peakRssMb, summary.peakFootprintBytes, summary.cpuSeconds, summary.diskReadBytes, summary.diskWriteBytes, unsampled)
        CounterCoverage(summary.processes, summary.observedProcessCount)
        summary.roles.forEach { r ->
            DetailSection("Role: ${r.role}")
            DetailRow("Observed processes", r.observedProcesses?.toString() ?: "unavailable")
            DetailRow("Max observed parallelism", r.maxParallelism?.toString() ?: "unavailable")
            SessionMetrics(r.peakRssMb, r.peakFootprintBytes, r.cpuSeconds, r.diskReadBytes, r.diskWriteBytes, r.observedProcesses == 0L)
            CounterCoverage(summary.processes.filter { it.type == r.role }, r.observedProcesses)
        }
    }
}

@Composable
private fun SessionMetrics(rss: Long?, footprint: Long?, cpu: Double?, read: Long?, write: Long?, unsampled: Boolean) {
    val missing = if (unsampled) "not sampled" else "unavailable"
    DetailRow("Peak observed RSS", if (unsampled) missing else rss?.let { "$it MB" } ?: missing)
    DetailRow("Peak observed footprint", if (unsampled) missing else footprint?.let(::formatCompactBytes) ?: missing)
    DetailRow("CPU seconds", if (unsampled) missing else cpu?.let { String.format(Locale.ROOT, "%.2f s", it) } ?: missing)
    DetailRow("Disk read", if (unsampled) missing else read?.let(::formatCompactBytes) ?: missing)
    DetailRow("Disk write", if (unsampled) missing else write?.let(::formatCompactBytes) ?: missing)
}

@Composable
private fun CounterCoverage(processes: List<BuildSessionProcess>, count: Long?) {
    fun coverage(available: Int): String = if (count == null || count != processes.size.toLong()) {
        "coverage unavailable"
    } else {
        "$available/$count observed processes"
    }
    DetailRow("Footprint coverage", coverage(processes.count { it.peakFootprintBytes != null }))
    DetailRow("CPU coverage", coverage(processes.count { it.cpuSeconds != null }))
    DetailRow("Disk read coverage", coverage(processes.count { it.diskReadBytes != null }))
    DetailRow("Disk write coverage", coverage(processes.count { it.diskWriteBytes != null }))
}
