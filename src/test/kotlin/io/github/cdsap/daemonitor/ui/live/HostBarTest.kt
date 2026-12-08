package io.github.cdsap.daemonitor.ui.live

import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.runComposeUiTest
import io.github.cdsap.daemonitor.remote.HostPhase
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.HostUiState
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import kotlin.test.Test
import kotlin.test.assertEquals

@OptIn(ExperimentalTestApi::class)
class HostBarTest {
    @Test
    fun `selecting this machine leaves the remote alias and shows read only status`() = runComposeUiTest {
        var selected: HostTarget = HostTarget.Remote("linux-dev")
        setContent {
            WatcherTheme {
                HostBar(
                    state = HostUiState(
                        aliases = listOf("linux-dev"),
                        target = HostTarget.Remote("linux-dev"),
                        phase = HostPhase.Ready,
                    ),
                    onSelect = { selected = it },
                    onAddAlias = {},
                )
            }
        }
        onNodeWithText("remote read-only").assertExists()
        onNodeWithTag("host-local").performClick()
        assertEquals(HostTarget.ThisMachine, selected)
    }
}
