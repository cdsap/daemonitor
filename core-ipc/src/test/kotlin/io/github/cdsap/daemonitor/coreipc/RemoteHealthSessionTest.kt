package io.github.cdsap.daemonitor.coreipc

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class RemoteHealthSessionTest {
    private fun health(version: String = "1.4.1", instance: String = "core-1") =
        """{"host_id":"host","core_instance_id":"$instance","storage_id":"store","version":"$version"}"""

    @Test
    fun `a different product version is refused before a later read`() {
        val session = RemoteHealthSession("1.4.1")
        assertEquals(
            "core version 9.9.9 does not match client 1.4.1",
            session.accept(health(version = "9.9.9")),
        )
    }

    @Test
    fun `the same core stays accepted and a replacement is refused`() {
        val session = RemoteHealthSession("1.4.1")
        assertNull(session.accept(health()))
        assertNull(session.accept(health()))
        assertEquals(
            "Core identity changed or unavailable; reconnect required",
            session.accept(health(instance = "restarted")),
        )
    }
}
