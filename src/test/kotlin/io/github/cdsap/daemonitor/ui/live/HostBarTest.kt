package io.github.cdsap.daemonitor.ui.live

import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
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
    fun `selector lists saved connections and leaves the alias field off Live`() = runComposeUiTest {
        var selected: HostTarget = HostTarget.Remote("linux-dev")
        setContent {
            WatcherTheme {
                HostSelector(
                    state = HostUiState(
                        aliases = listOf("linux-dev"),
                        target = HostTarget.Remote("linux-dev"),
                        phase = HostPhase.Ready,
                    ),
                    onSelect = { selected = it },
                )
            }
        }
        onNodeWithText("remote read-only").assertExists()
        onNodeWithTag("host-alias-field").assertDoesNotExist()
        onNodeWithTag("host-selector").performClick()
        onNodeWithTag("host-local").performClick()
        assertEquals(HostTarget.ThisMachine, selected)
    }
}

@OptIn(ExperimentalTestApi::class)
class ConnectionsScreenTest {
    @Test
    fun `adds an alias on the connections page and can mark one current`() = runComposeUiTest {
        var added = ""
        var selected: HostTarget = HostTarget.Remote("linux-dev")
        setContent {
            WatcherTheme {
                ConnectionsScreen(
                    state = HostUiState(
                        aliases = listOf("linux-dev"),
                        target = selected,
                        phase = HostPhase.Ready,
                    ),
                    onSelect = { selected = it },
                    onAddAlias = { added = it },
                )
            }
        }
        onNodeWithText("linux-dev").assertExists()
        onNodeWithText("Current").assertExists()
        onNodeWithTag("host-alias-field").performTextInput("build-box")
        onNodeWithTag("host-alias-add").performClick()
        assertEquals("build-box", added)
        onNodeWithTag("connection-local").performClick()
        assertEquals(HostTarget.ThisMachine, selected)
    }
}
