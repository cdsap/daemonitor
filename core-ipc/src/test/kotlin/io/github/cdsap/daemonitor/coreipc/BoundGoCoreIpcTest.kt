package io.github.cdsap.daemonitor.coreipc

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals

class BoundGoCoreIpcTest {
    private val identity = CoreIdentity("host", "instance", "storage")
    private fun health(instance: String = "instance", host: String = "host", storage: String = "storage") =
        """{"host_id":"$host","core_instance_id":"$instance","storage_id":"$storage"}"""

    @Test
    fun `discard responses arriving across a peer change even with a cloned host id`() {
        for (changed in listOf(health(instance = "restarted"), health(host = "other"), health(storage = "other"), "{}")) {
            var current = health()
            val client = BoundGoCoreIpc(GoCoreIpc { path ->
                if (path == "/v1/health") current else { current = changed; "old response" }
            }, identity)
            assertFailsWith<GoCoreUnavailableException> { client.get("/v1/processes") }
            assertFalse(client.isCurrent)
            current = health()
            assertFailsWith<GoCoreUnavailableException> { client.get("/v1/processes") }
        }
    }

    @Test
    fun `connections have distinct scope and closing one rejects pending results`() {
        val first = BoundGoCoreIpc(GoCoreIpc { health() }, identity)
        val second = BoundGoCoreIpc(GoCoreIpc { health() }, identity)
        assertNotEquals(first.connectionId, second.connectionId)
        assertEquals(health(), first.get("/v1/host"))
        first.close()
        assertFailsWith<GoCoreUnavailableException> { first.get("/v1/host") }
        assertEquals(health(), second.get("/v1/host"))
    }

    @Test
    fun `legacy fields and lost local storage proof fail closed`() {
        val legacy = BoundGoCoreIpc(GoCoreIpc { error("must not fetch") }, null)
        assertFailsWith<GoCoreUnavailableException> { legacy.get("/v1/processes") }
        val changed = BoundGoCoreIpc(GoCoreIpc { health() }, identity) { false }
        assertFailsWith<GoCoreUnavailableException> { changed.get("/v1/builds") }
    }
}
