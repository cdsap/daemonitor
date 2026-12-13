package io.github.cdsap.daemonitor.distribution

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class CapabilityPolicyTest {
    @Test
    fun `Store is read only and direct keeps existing capabilities`() {
        for (channel in DistributionChannel.entries) {
            val policy = CapabilityPolicy(channel)
            val expected = channel == DistributionChannel.DIRECT
            listOf(policy.jvmDiagnostics, policy.processTermination, policy.externalCommands,
                policy.ssh, policy.mcp, policy.backgroundRelaunch, policy.githubUpdater).forEach {
                assertEquals(expected, it)
                if (!it) assertFailsWith<IllegalStateException> { policy.requireAllowed(it) }
            }
        }
    }
}
