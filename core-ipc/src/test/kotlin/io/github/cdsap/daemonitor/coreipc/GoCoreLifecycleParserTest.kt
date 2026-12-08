package io.github.cdsap.daemonitor.coreipc

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class GoCoreLifecycleParserTest {
    @Test
    fun `empty lanes stay empty and a null exit time is not stored`() {
        val snapshot = GoCoreSnapshotParser.parseLifecycle(
            """{"schema_version":1,"host_id":"host-a","since_ms":10,"until_ms":20,"limitations":["unobserved_processes_are_omitted"],"lanes":[]}""",
        )
        assertEquals("host-a", snapshot.hostId)
        assertEquals(listOf("unobserved_processes_are_omitted"), snapshot.limitations)
        assertEquals(emptyList(), snapshot.lanes)
    }

    @Test
    fun `pid reuse stays on separate lanes and disappearance is not an exit`() {
        val snapshot = GoCoreSnapshotParser.parseLifecycle(
            """{"schema_version":1,"host_id":"host-a","since_ms":1,"until_ms":9,"lanes":[
                {"process_instance_id":"host-a:7:100","host_id":"host-a","pid":7,"create_time_ms":100,"first_observed_ms":140,"last_observed_ms":180,"state":"disappeared","disappearance_detected_at_ms":200,"exit_time_ms":null,"association":"ambiguous","sessions":["s1","s2"],"gaps":[{"from_ms":150,"until_ms":160,"state":"unknown"}],"limitations":["disappearance_is_not_exit_time","missing_intervals_unknown"]},
                {"process_instance_id":"host-a:7:300","host_id":"host-a","pid":7,"create_time_ms":300,"first_observed_ms":300,"last_observed_ms":400,"state":"active","exit_time_ms":null,"association":"confirmed","sessions":[],"gaps":[],"limitations":[]}
            ]}""",
        )
        assertEquals(2, snapshot.lanes.size)
        val disappeared = snapshot.lanes[0]
        assertEquals(100, disappeared.createTimeMs)
        assertEquals(140, disappeared.firstObservedMs)
        assertEquals(200, disappeared.disappearanceDetectedAtMs)
        assertEquals("ambiguous", disappeared.association)
        assertEquals(listOf("s1", "s2"), disappeared.sessions)
        assertEquals(150, disappeared.gaps.single().fromMs)
        assertEquals("disappearance_is_not_exit_time", disappeared.limitations[0])
        assertNull(snapshot.lanes[1].disappearanceDetectedAtMs)
        assertEquals(300, snapshot.lanes[1].createTimeMs)
    }

    @Test
    fun `missing lanes list is an error`() {
        assertFailsWith<IllegalStateException> {
            GoCoreSnapshotParser.parseLifecycle("""{"schema_version":1}""")
        }
    }
}
