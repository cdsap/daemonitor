package io.github.cdsap.daemonitor.application

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SshAliasTest {
    @Test
    fun `argv keeps strict checking and a fixed remote command`() {
        val argv = sshBridgeArgv("linux-dev")
        assertEquals("ssh", argv?.first())
        assertEquals(listOf("daemonitor-cored", "remote-bridge"), argv?.takeLast(2))
        assertTrue(argv!!.contains("StrictHostKeyChecking=yes"))
        assertTrue(argv.none { it.contains("StrictHostKeyChecking=no") })
    }

    @Test
    fun `metacharacters and option injection are rejected`() {
        listOf("", "-oProxyCommand=id", "host;rm", "host name", "host\n", "../x", "user@host/id").forEach { raw ->
            assertNull(parseSshAlias(raw), raw)
            assertNull(sshBridgeArgv(raw), raw)
        }
    }
}
