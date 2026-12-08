package io.github.cdsap.daemonitor.application

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class LifecycleLaneTest {
    @Test
    fun `a gap inside the observed span is unknown and the flanks stay unobserved`() {
        val segments = lifecycleLaneSegments(
            sinceMs = 0,
            untilMs = 200,
            firstObservedMs = 50,
            lastObservedMs = 150,
            gaps = listOf(LifecycleGap(80, 90)),
        )
        assertEquals(
            listOf(
                LifecycleSegment(LifecycleSegmentKind.UNOBSERVED, 0, 50),
                LifecycleSegment(LifecycleSegmentKind.OBSERVED, 50, 80),
                LifecycleSegment(LifecycleSegmentKind.UNKNOWN, 80, 90),
                LifecycleSegment(LifecycleSegmentKind.OBSERVED, 90, 150),
                LifecycleSegment(LifecycleSegmentKind.UNOBSERVED, 150, 200),
            ),
            segments,
        )
        assertTrue(segments.none { it.kind.name.contains("EXIT") })
    }

    @Test
    fun `a gap outside the observed span is dropped and does not split the lane`() {
        val segments = lifecycleLaneSegments(
            sinceMs = 100,
            untilMs = 200,
            firstObservedMs = 50,
            lastObservedMs = 150,
            gaps = listOf(LifecycleGap(80, 90)),
        )
        assertEquals(
            listOf(
                LifecycleSegment(LifecycleSegmentKind.OBSERVED, 100, 150),
                LifecycleSegment(LifecycleSegmentKind.UNOBSERVED, 150, 200),
            ),
            segments,
        )
    }

    @Test
    fun `an inverted observation range does not invent a lane`() {
        val segments = lifecycleLaneSegments(
            sinceMs = 0,
            untilMs = 100,
            firstObservedMs = 80,
            lastObservedMs = 10,
            gaps = emptyList(),
        )
        assertEquals(listOf(LifecycleSegment(LifecycleSegmentKind.UNOBSERVED, 0, 100)), segments)
    }

    @Test
    fun `a short observed interval keeps a visible drawing weight`() {
        val segments = lifecycleLaneSegments(0, 1_000, 0, 1, emptyList())
        val weights = lifecycleLaneWeights(segments)
        val observed = weights[segments.indexOfFirst { it.kind == LifecycleSegmentKind.OBSERVED }]
        assertTrue(observed / weights.sum() > 0.05f)
    }
}
