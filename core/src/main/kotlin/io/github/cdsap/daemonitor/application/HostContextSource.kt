package io.github.cdsap.daemonitor.application

import io.github.cdsap.daemonitor.domain.model.PlatformMetric

/** Optional host-wide data supplied by the active collector. */
interface HostContextSource {
    fun host(): HostContext
    fun capabilities(): List<MetricCapability>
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
