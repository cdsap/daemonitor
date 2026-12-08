package io.github.cdsap.daemonitor.application

import io.github.cdsap.daemonitor.domain.model.PlatformMetric

/** Optional host-wide data supplied by the active collector. */
interface HostContextSource {
    fun host(): HostContext
    fun capabilities(): List<MetricCapability>

    /**
     * Diagnostic assessments for one incarnation.
     * The JVM collector leaves this unavailable; it does not invent rule results.
     */
    fun diagnostics(pid: Long, createTimeMs: Long, sinceMs: Long, untilMs: Long): DiagnosticReport =
        DiagnosticReport.Unavailable

    /**
     * Incarnation lanes for one process. The JVM collector leaves this unavailable.
     * Exit time is not part of the report.
     */
    fun lifecycle(pid: Long, createTimeMs: Long, sinceMs: Long, untilMs: Long): LifecycleReport =
        LifecycleReport.Unavailable
}

/** One rule result from GET /v1/diagnostics. An empty ready list means no rules ran. */
data class ProcessDiagnostic(
    val ruleId: String,
    val assessment: String,
    val severity: String,
    val explanation: String,
    val limitations: List<String>,
)

sealed interface DiagnosticReport {
    data object Unavailable : DiagnosticReport
    data class Ready(val rules: List<ProcessDiagnostic>) : DiagnosticReport
}

data class HostContext(
    val sampledAtMs: Long?,
    val logicalProcessors: Long?,
    val cpuPercent: Double?,
    val memoryUsedBytes: Long?,
    val memoryTotalBytes: Long?,
    val scope: String? = null,
    val memoryPressure: PlatformMetric<String> = PlatformMetric(),
    val thermalState: PlatformMetric<String> = PlatformMetric(),
)

data class MetricCapability(val name: String, val availability: String)
