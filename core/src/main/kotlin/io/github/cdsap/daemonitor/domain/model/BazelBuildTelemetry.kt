package io.github.cdsap.daemonitor.domain.model

/** Parsed `builds.bazel_profile` JSON summary written by `cored`. */
data class BazelProfileSummary(
    val bazelVersion: String? = null,
    val date: String? = null,
    val phaseSeconds: Map<String, Double> = emptyMap(),
    val criticalPathSeconds: Double? = null,
    val criticalPathComponents: Int? = null,
    val peakCounters: Map<String, Double> = emptyMap(),
)

/** Parsed entry from `builds.window_summaries` JSON array written by `cored`. */
data class BazelWindowSummary(
    val pid: Long,
    val processType: String? = null,
    val sampleCount: Int = 0,
    val firstRssMb: Long = 0,
    val peakRssMb: Long = 0,
    val lastRssMb: Long = 0,
    val deltaRssMb: Long = 0,
    val firstHeapUsedMb: Long? = null,
    val peakHeapUsedMb: Long? = null,
    val lastHeapUsedMb: Long? = null,
    val deltaHeapUsedMb: Long? = null,
    val deltaTotalGcCount: Long? = null,
    val deltaYoungGcTimeMs: Long? = null,
    val deltaOldGcTimeMs: Long? = null,
)

/** Parsed projection of `bazel_build_details` (schema_version = 1) for UI display. */
data class BazelDetailsSummary(
    val bazelVersion: String? = null,
    val sourceFormat: String? = null,
    val collectionState: String? = null,
    val analysisPhaseMs: Long? = null,
    val executionPhaseMs: Long? = null,
    val wallTimeMs: Long? = null,
    val cpuTimeMs: Long? = null,
    val actionsCreated: Long? = null,
    val actionsExecuted: Long? = null,
    val remoteCacheHits: Long? = null,
    val localCacheHits: Long? = null,
    val localCacheMisses: Long? = null,
    val usedHeapPostBuildBytes: Long? = null,
    val peakPostGcHeapBytes: Long? = null,
    val peakPostGcTenuredBytes: Long? = null,
    val workerCount: Int? = null,
    val testsTotal: Int? = null,
    val testsPassed: Int? = null,
    val testsFailed: Int? = null,
    val testsFlaky: Int? = null,
    val testsTimeout: Int? = null,
    val testsCached: Int? = null,
    val abortReason: String? = null,
    val summary: String? = null,
) {
    val hasTiming: Boolean
        get() = analysisPhaseMs != null || executionPhaseMs != null || wallTimeMs != null || cpuTimeMs != null

    val hasTests: Boolean
        get() = testsTotal != null || testsPassed != null || testsFailed != null ||
            testsFlaky != null || testsTimeout != null || testsCached != null

    val hasActions: Boolean
        get() = actionsCreated != null || actionsExecuted != null || remoteCacheHits != null ||
            localCacheHits != null || localCacheMisses != null

    val hasMemory: Boolean
        get() = usedHeapPostBuildBytes != null || peakPostGcHeapBytes != null || peakPostGcTenuredBytes != null
}
