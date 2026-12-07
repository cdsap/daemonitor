package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.application.ProcessTimeline
import io.github.cdsap.daemonitor.application.ProcessTimelineQuery
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ProcessLifecycleViewModelTest {
    @Test
    fun `changing filters and invalidating connections discards stale timeline evidence`() {
        val vm = ProcessLifecycleViewModel()
        val old = vm.begin()
        val current = vm.begin()
        val timeline = ProcessTimeline(ProcessTimelineQuery(hostId = "h", sinceMs = 10, untilMs = 100), emptyList(), emptyList())
        vm.complete(old, timeline, null)
        assertTrue(vm.state.value.loading)
        vm.complete(current, timeline, null)
        assertEquals(timeline, vm.state.value.timeline)
        assertFalse(vm.state.value.loading)
        vm.invalidate()
        vm.complete(current, timeline, null)
        assertNull(vm.state.value.timeline)
        assertTrue(vm.state.value.error!!.contains("reconnect"))
    }

    @Test
    fun `only observations within window have markers and boundaries do not invent observations`() {
        val query = ProcessTimelineQuery(hostId = "h", sinceMs = 100, untilMs = 200)
        assertNull(lifecyclePosition(10, query))
        assertNull(lifecyclePosition(201, query))
        assertEquals(0f, lifecyclePosition(100, query))
        assertEquals(0.5f, lifecyclePosition(150, query))
        assertEquals(1f, lifecyclePosition(200, query))
    }
}
