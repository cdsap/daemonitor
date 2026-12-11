package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.runComposeUiTest
import io.github.cdsap.daemonitor.remote.HostDirectory
import io.github.cdsap.daemonitor.remote.HostPhase
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.HostUiState
import io.github.cdsap.daemonitor.remote.SshAliasStore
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
                    onRemoveAlias = {},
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

    @Test
    fun `only saved aliases can be removed and Live lists what remains`() = runComposeUiTest {
        val hosts = HostDirectory(SshAliasStore())
        hosts.addAlias("lab")
        hosts.addAlias("other")
        setContent {
            val state = hosts.state.collectAsState().value
            WatcherTheme {
                Column {
                    HostSelector(state, onSelect = { hosts.select(it) })
                    ConnectionsScreen(
                        state = state,
                        onSelect = { hosts.select(it) },
                        onAddAlias = { hosts.addAlias(it) },
                        onRemoveAlias = { hosts.removeAlias(it) },
                    )
                }
            }
        }
        onNodeWithContentDescription("Remove This machine").assertDoesNotExist()
        assertEquals(
            onNodeWithTag("connection-local").fetchSemanticsNode().boundsInRoot.height,
            onNodeWithTag("connection-lab").fetchSemanticsNode().boundsInRoot.height,
        )
        onNodeWithContentDescription("Remove lab").performClick()
        onNodeWithTag("connection-lab").assertDoesNotExist()
        onNodeWithTag("connection-local").assertExists()
        onNodeWithContentDescription("Remove other").assertExists()
        // Clicking the nested remove button must not select its row.
        assertEquals(HostTarget.ThisMachine, hosts.state.value.target)
        onNodeWithTag("host-selector").performClick()
        onNodeWithTag("host-lab").assertDoesNotExist()
        onNodeWithTag("host-other").assertExists()
        onNodeWithTag("host-local").performClick()
        assertEquals(HostTarget.ThisMachine, hosts.state.value.target)
        onNodeWithContentDescription("Remove other").performClick()
        onNodeWithTag("connection-other").assertDoesNotExist()
        onNodeWithTag("connection-local").assertExists()
        onNodeWithTag("host-selector").performClick()
        onNodeWithTag("host-other").assertDoesNotExist()
        onNodeWithTag("host-local").assertExists()
    }
}
