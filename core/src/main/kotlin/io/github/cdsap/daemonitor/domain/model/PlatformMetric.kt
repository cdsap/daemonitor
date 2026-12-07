package io.github.cdsap.daemonitor.domain.model

/** Preserve collector availability and provenance even when no value was collected. */
data class PlatformMetric<T>(
    val value: T? = null,
    val availability: String = "not_collected",
    val sampledAtMs: Long? = null,
    val source: String? = null,
)

data class ResourceConstraints(
    val scope: String? = null,
    val cpuQuotaCores: PlatformMetric<Double> = PlatformMetric(),
    val memoryLimitBytes: PlatformMetric<Long> = PlatformMetric(),
)
