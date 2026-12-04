package io.github.cdsap.daemonitor.domain.model

/** Read-only projection of cored's persisted daemonitor.observation.v1 rollup. */
data class BuildSessionSummary(
    val sessionId: String,
    val observedProcessCount: Long?,
    val maxParallelism: Long?,
    val peakRssMb: Long?,
    val peakFootprintBytes: Long?,
    val cpuSeconds: Double?,
    val diskReadBytes: Long?,
    val diskWriteBytes: Long?,
    val concurrentOverlap: Boolean,
    val processes: List<BuildSessionProcess>,
    val roles: List<BuildSessionRole>,
)

data class BuildSessionProcess(
    val pid: Long,
    val startTimeMs: Long?,
    val type: String,
    val association: String,
    val sampleCount: Long?,
    val peakRssMb: Long?,
    val peakFootprintBytes: Long?,
    val cpuSeconds: Double?,
    val diskReadBytes: Long?,
    val diskWriteBytes: Long?,
    val notes: String?,
)

data class BuildSessionRole(
    val role: String,
    val observedProcesses: Long?,
    val maxParallelism: Long?,
    val peakRssMb: Long?,
    val peakFootprintBytes: Long?,
    val cpuSeconds: Double?,
    val diskReadBytes: Long?,
    val diskWriteBytes: Long?,
)
