package io.github.cdsap.daemonitor.application

/** Rendering-neutral persisted lifecycle evidence, available only from a capable core. */
interface ProcessTimelineSource {
    fun timeline(query: ProcessTimelineQuery): ProcessTimeline
}

data class ProcessTimelineQuery(
    val hostId: String = "",
    val sinceMs: Long,
    val untilMs: Long,
    val limit: Int = 5000,
    val instanceId: String = "",
    val sessionId: String = "",
    val role: String = "",
    val ecosystem: String = "",
) {
    fun validate() {
        require(sinceMs > 0 && untilMs >= sinceMs && untilMs - sinceMs <= MAX_WINDOW_MS)
        require(limit in 1..5000)
        require(hostId.length <= 256 && instanceId.length <= 512 && sessionId.length <= 256 && role.length <= 128)
    }

    companion object { const val MAX_WINDOW_MS = 7 * 24 * 60 * 60 * 1000L }
}

data class ProcessTimeline(
    val query: ProcessTimelineQuery,
    val lanes: List<ProcessLifecycleLane>,
    val limitations: List<String>,
)

data class ProcessLifecycleLane(
    val instanceId: String,
    val hostId: String,
    val pid: Long,
    val createTimeMs: Long,
    val role: String,
    val ecosystem: String,
    val firstObservedMs: Long,
    val lastObservedMs: Long,
    val disappearanceDetectedMs: Long?,
    val state: String,
    val relationships: List<ProcessTimelineRelationship>,
    val events: List<ProcessTimelineEvent>,
)

data class ProcessTimelineRelationship(val sessionId: String, val ecosystem: String, val association: String)
data class ProcessTimelineEvent(
    val timestampMs: Long,
    val eventType: String,
    val schemaVersion: Long,
    val instanceId: String,
    val pid: Long,
    val processType: String,
    val source: String,
)
