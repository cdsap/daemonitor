package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.LifecycleReport
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue

class RemoteLifecycleTest {
    @Test
    fun `bridge lifecycle uses the core host and keeps a distant core clock`() {
        val calls = mutableListOf<String>()
        val report = remoteLifecycle(
            get = { path ->
                calls += path
                when {
                    path == "/v1/health" -> """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1"}"""
                    path.startsWith("/v1/lifecycle?") -> """{"host_id":"host-a","since_ms":0,"until_ms":1800000,"limitations":[],"lanes":[{"process_instance_id":"host-a:7:4102444800000","host_id":"host-a","pid":7,"create_time_ms":4102444800000,"first_observed_ms":4102444805000,"last_observed_ms":4102444810000,"state":"disappeared","disappearance_detected_at_ms":4102444815000,"association":"none","sessions":[],"gaps":[],"limitations":[]}]}"""
                    else -> error(path)
                }
            },
            pid = 7,
            createTimeMs = 4_102_444_800_000L,
            sinceMs = 0,
            untilMs = 1_800_000L,
        )
        val ready = assertIs<LifecycleReport.Ready>(report)
        val lane = ready.snapshot.lanes.single()
        assertEquals(4_102_444_800_000L, lane.createTimeMs)
        assertEquals(4_102_444_805_000L, lane.firstObservedMs)
        assertEquals(4_102_444_810_000L, lane.lastObservedMs)
        assertEquals(4_102_444_815_000L, lane.disappearanceDetectedAtMs)
        assertTrue(calls[0] == "/v1/health")
        assertTrue(calls[1].contains("host_id=host-a"))
        assertTrue(calls[1].contains("create_time_ms=4102444800000"))
        assertTrue(calls[1].contains("since_ms=0"))
        assertTrue(calls[1].contains("until_ms=1800000"))
    }
}
