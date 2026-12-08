package io.github.cdsap.daemonitor.application

/**
 * One incarnation lane from GET /v1/lifecycle.
 * [createTimeMs] is the OS start. [firstObservedMs] is the first poll.
 * Disappearance is a missed poll. Exit time is never present.
 */
data class LifecycleLane(
    val processInstanceId: String,
    val hostId: String,
    val pid: Long,
    val createTimeMs: Long,
    val firstObservedMs: Long,
    val lastObservedMs: Long,
    val state: String,
    val disappearanceDetectedAtMs: Long?,
    val association: String,
    val sessions: List<String>,
    val gaps: List<LifecycleGap>,
    val limitations: List<String>,
)

data class LifecycleGap(val fromMs: Long, val untilMs: Long)

data class LifecycleSnapshot(
    val hostId: String,
    val sinceMs: Long,
    val untilMs: Long,
    val limitations: List<String>,
    val lanes: List<LifecycleLane>,
)

sealed interface LifecycleReport {
    data object Unavailable : LifecycleReport
    data class Ready(val snapshot: LifecycleSnapshot) : LifecycleReport
}

enum class LifecycleSegmentKind { UNOBSERVED, OBSERVED, UNKNOWN }

/** A drawn interval. [UNKNOWN] is a missing sample range, not an exit. */
data class LifecycleSegment(val kind: LifecycleSegmentKind, val fromMs: Long, val untilMs: Long)

/**
 * Splits one lane across the query window.
 * Time before the first observation and after the last observation is [LifecycleSegmentKind.UNOBSERVED].
 * A gap inside the observed span is [LifecycleSegmentKind.UNKNOWN]. No segment means the process exited.
 */
fun lifecycleLaneSegments(
    sinceMs: Long,
    untilMs: Long,
    firstObservedMs: Long,
    lastObservedMs: Long,
    gaps: List<LifecycleGap>,
): List<LifecycleSegment> {
    if (untilMs <= sinceMs || lastObservedMs < firstObservedMs) {
        return if (untilMs > sinceMs) listOf(LifecycleSegment(LifecycleSegmentKind.UNOBSERVED, sinceMs, untilMs)) else emptyList()
    }
    val observedFrom = maxOf(sinceMs, firstObservedMs)
    val observedUntil = minOf(untilMs, lastObservedMs)
    if (observedUntil <= observedFrom) {
        return listOf(LifecycleSegment(LifecycleSegmentKind.UNOBSERVED, sinceMs, untilMs))
    }
    val result = mutableListOf<LifecycleSegment>()
    fun add(kind: LifecycleSegmentKind, from: Long, until: Long) {
        val start = maxOf(from, sinceMs)
        val end = minOf(until, untilMs)
        if (end > start) result += LifecycleSegment(kind, start, end)
    }
    add(LifecycleSegmentKind.UNOBSERVED, sinceMs, observedFrom)
    val clipped = gaps.mapNotNull { gap ->
        val start = maxOf(gap.fromMs, observedFrom)
        val end = minOf(gap.untilMs, observedUntil)
        if (end > start) start to end else null
    }.sortedBy { it.first }
    var cursor = observedFrom
    for ((start, end) in clipped) {
        if (start > cursor) add(LifecycleSegmentKind.OBSERVED, cursor, start)
        add(LifecycleSegmentKind.UNKNOWN, start, end)
        cursor = maxOf(cursor, end)
    }
    if (cursor < observedUntil) add(LifecycleSegmentKind.OBSERVED, cursor, observedUntil)
    add(LifecycleSegmentKind.UNOBSERVED, observedUntil, untilMs)
    return result
}

/**
 * Drawing weights. An observed or unknown interval under 8% of the window is raised to 8%
 * so a short gap stays visible. The timestamps on the lane stay exact; this does not add time.
 */
fun lifecycleLaneWeights(segments: List<LifecycleSegment>): List<Float> {
    val durations = segments.map { (it.untilMs - it.fromMs).coerceAtLeast(0).toFloat() }
    val total = durations.sum()
    if (total <= 0f) return emptyList()
    val floor = 0.08f * total
    return durations.map { duration ->
        if (duration > 0f && duration < floor) floor else duration
    }
}
