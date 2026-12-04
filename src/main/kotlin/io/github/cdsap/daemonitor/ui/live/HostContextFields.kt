package io.github.cdsap.daemonitor.ui.live

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import io.github.cdsap.daemonitor.application.HostContext
import io.github.cdsap.daemonitor.domain.model.PlatformMetric
import io.github.cdsap.daemonitor.domain.model.ResourceConstraints
import io.github.cdsap.daemonitor.ui.common.DetailRow
import kotlinx.coroutines.delay
import java.time.Instant
import java.util.Locale

@Composable
internal fun HostContextFields(host: HostContext) {
    var nowMs by remember { mutableStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1_000)
            nowMs = System.currentTimeMillis()
        }
    }
    hostContextRows(host, nowMs).forEach { (label, value) -> DetailRow(label, value) }
}

internal fun hostContextRows(host: HostContext, nowMs: Long): List<Pair<String, String>> = buildList {
    val used = host.memoryUsedBytes
    val total = host.memoryTotalBytes
    add("Scope" to (host.scope ?: "unavailable"))
    add("Logical processors" to (host.logicalProcessors?.toString() ?: "unavailable"))
    add("Host CPU" to (host.cpuPercent?.let { String.format(Locale.ROOT, "%.1f%%", it) } ?: "unavailable"))
    add("Host memory" to if (used != null && total != null) {
        "${used / 1048576} / ${total / 1048576} MB"
    } else "unavailable")
    add("Host sampled" to hostObservation(host.sampledAtMs, nowMs))
    metric("Memory pressure", host.memoryPressure) { it }
    add("Memory pressure observed" to hostObservation(host.memoryPressure.sampledAtMs, nowMs))
    metric("Thermal state", host.thermalState) { it }
    add("Thermal state observed" to hostObservation(host.thermalState.sampledAtMs, nowMs))
}

@Composable
internal fun ResourceConstraintFields(resource: ResourceConstraints) {
    resourceConstraintRows(resource).forEach { (label, value) -> DetailRow(label, value) }
}

internal fun resourceConstraintRows(resource: ResourceConstraints): List<Pair<String, String>> = buildList {
    val scope = resource.scope
    if (scope != null) {
        add("Constraint scope" to scope)
        metric("CPU quota", resource.cpuQuotaCores) { "$it cores" }
        metric("Memory limit", resource.memoryLimitBytes) { "${it / 1048576} MB" }
    }
}

private fun <T> MutableList<Pair<String, String>>.metric(label: String, metric: PlatformMetric<T>, format: (T) -> String) {
    add(label to if (metric.availability == "available") {
        metric.value?.let(format)?.takeIf { it.isNotBlank() } ?: "not_collected"
    } else metric.availability)
    add("$label source" to (metric.source ?: "unavailable"))
}

// Host context refreshes every 30s; allow two refresh periods before marking it stale.
private fun hostObservation(sampledAtMs: Long?, nowMs: Long): String {
    if (sampledAtMs == null || sampledAtMs <= 0) return "observation unavailable"
    val state = if (nowMs - sampledAtMs > 60_000) "stale" else "fresh"
    return "$state · ${Instant.ofEpochMilli(sampledAtMs)}"
}
