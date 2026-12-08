package io.github.cdsap.daemonitor.remote

import java.nio.file.Files
import kotlin.io.path.readLines
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class HostDirectoryTest {
    @Test
    fun `a late result from the previous host is ignored`() {
        val hosts = HostDirectory(SshAliasStore())
        val first = hosts.select(HostTarget.Remote("linux-dev"))
        val second = hosts.select(HostTarget.Remote("mac-mini"))
        assertFalse(hosts.accept(first))
        assertTrue(hosts.accept(second))
        assertEquals(HostTarget.Remote("mac-mini"), hosts.state.value.target)
        hosts.fail(first, "stale linux-dev", retry = false)
        assertEquals(HostPhase.Ready, hosts.state.value.phase)
    }

    @Test
    fun `saved aliases reject secrets and option injection`() {
        val path = Files.createTempDirectory("ssh-aliases").resolve("ssh-aliases.txt")
        val store = SshAliasStore(path)
        val hosts = HostDirectory(store)
        assertFalse(hosts.addAlias("IdentityFile=/tmp/key"))
        assertFalse(hosts.addAlias("-oProxyCommand=id"))
        assertTrue(hosts.addAlias("linux-dev"))
        val reloaded = SshAliasStore(path).load()
        assertEquals(listOf("linux-dev"), reloaded)
        assertFalse(path.readLines().any { it.contains("IdentityFile") || it.contains("ProxyCommand") })
    }
}
