package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.distribution.DistributionChannel
import io.github.cdsap.daemonitor.ui.settings.SettingsUiState
import io.github.cdsap.daemonitor.ui.settings.SettingsViewModel
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

/** Run with DIRECT and -Pdaemonitor.distribution=APP_STORE to exercise embedded policy. */
class ChannelBackendPolicyTest {
    @Test
    fun `MCP backend checks channel before constructing a server`() {
        var calls = 0
        assertEquals(CapabilityPolicy.current.channel == DistributionChannel.DIRECT, CapabilityPolicy.current.localMcpHttp)
        val controller = McpServiceController { _, _ -> calls++; error("test factory") }
        val result = controller.start(0, "test-only")
        assertEquals(if (CapabilityPolicy.current.localMcpHttp) 1 else 0, calls)
        assertFalse(result.isSuccess)
        assertFalse(controller.isRunning)
        controller.stop()
    }

    @Test
    fun `Settings cannot enable unavailable MCP`() {
        var calls = 0
        val model = SettingsViewModel(
            initial = SettingsUiState(mcpAvailable = false), onMcpEnabledChange = { calls++ },
        )
        model.setMcpEnabled(true)
        assertFalse(model.state.value.mcpEnabled)
        assertEquals(0, calls)
        model.close()
    }

    @Test
    fun `Store entry points reject before external actions`() {
        val policy = CapabilityPolicy.current
        if (policy.channel == DistributionChannel.DIRECT) {
            assertEquals(true, policy.backgroundRelaunch)
            return
        }
        assertFailsWith<IllegalStateException> { RelaunchCommand.launch(RelaunchCommand.Options()) }
        assertFailsWith<IllegalStateException> { RelaunchCommand.launchInTerminal(RelaunchCommand.Options()) }
        assertFailsWith<IllegalStateException> { io.github.cdsap.daemonitor.remote.SshFrames("unused") }
        assertFailsWith<IllegalStateException> {
            DaemonitorMcpStdio.run(input = ByteArrayInputStream(byteArrayOf()), output = ByteArrayOutputStream())
        }
    }
}
