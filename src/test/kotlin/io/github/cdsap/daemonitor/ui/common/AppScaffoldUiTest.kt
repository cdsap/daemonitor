package io.github.cdsap.daemonitor.ui.common

import androidx.compose.material3.Text
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toPixelMap
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.runComposeUiTest
import io.github.cdsap.daemonitor.BuildInfo
import io.github.cdsap.daemonitor.persistence.AppearancePreference
import io.github.cdsap.daemonitor.ui.settings.McpUiState
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalTestApi::class)
class AppScaffoldUiTest {
    @Test
    fun `without SSH and MCP only supported controls appear and Settings remains reachable`() = runComposeUiTest {
        setContent {
            WatcherTheme {
                AppScaffold(
                    liveContent = { Text("Live content") },
                    historyContent = {},
                    settingsContent = { Text("Settings content") },
                    mcpState = null,
                )
            }
        }
        onNodeWithContentDescription("MCP stopped").assertDoesNotExist()
        onNodeWithText("Connections").assertDoesNotExist()
        onNodeWithText("Settings").performClick()
        onNodeWithText("Settings content").assertExists()
    }

    @Test
    fun `header shows the Daemonitor logo`() = runComposeUiTest {
        setContent {
            WatcherTheme {
                AppScaffold(
                    liveContent = { Text("Live") },
                    historyContent = { Text("History") },
                    settingsContent = { Text("Settings") },
                )
            }
        }

        onNodeWithContentDescription("Daemonitor logo").assertExists()
    }

    @Test
    fun `header shows application version and commit`() = runComposeUiTest {
        setContent {
            WatcherTheme {
                AppScaffold(
                    buildInfo = BuildInfo(version = "1.4.0", commit = "abc1234"),
                    liveContent = { Text("Live") },
                    historyContent = { Text("History") },
                    settingsContent = { Text("Settings") },
                )
            }
        }

        onNodeWithText("v1.4.0 · abc1234").assertExists()
        onNodeWithText("LOCAL").assertDoesNotExist()
    }

    @Test
    fun `left column switches between application screens`() = runComposeUiTest {
        setContent {
            WatcherTheme {
                AppScaffold(
                    liveContent = { Text("Live content") },
                    visualContent = { Text("Visual content") },
                    historyContent = { Text("History content") },
                    connectionsContent = { Text("Connections page") },
                    settingsContent = { Text("Settings content") },
                )
            }
        }

        onNodeWithTag("nav-rail").assertExists()
        onNodeWithTag("nav-live").assertIsSelected()
        onNodeWithText("Live content").assertExists()
        onNodeWithText("History content").assertDoesNotExist()
        onNodeWithText("Visual").performClick()
        onNodeWithText("Visual content").assertExists()
        onNodeWithText("Live content").assertDoesNotExist()
        onNodeWithTag("nav-visual").assertIsSelected()
        onNodeWithTag("nav-live").assertIsNotSelected()
        onNodeWithText("History").performClick()
        onNodeWithText("History content").assertExists()
        onNodeWithText("Visual content").assertDoesNotExist()
        onNodeWithText("Settings").performClick()
        onNodeWithText("Settings content").assertExists()
        onNodeWithText("History content").assertDoesNotExist()
        onNodeWithText("Connections").performClick()
        onNodeWithText("Connections page").assertExists()
        onNodeWithText("Settings content").assertDoesNotExist()
        onNodeWithTag("nav-connections").assertIsSelected()
    }

    @Test
    fun `selected destination uses the primary container in light and dark`() = runComposeUiTest {
        listOf(
            AppearancePreference.LIGHT to WatcherLightColors.primaryContainer,
            AppearancePreference.DARK to WatcherDarkColors.primaryContainer,
        ).forEach { (appearance, selectedColor) ->
            setContent {
                WatcherTheme(appearance = appearance) {
                    AppScaffold(
                        liveContent = { Text("Live content") },
                        historyContent = { Text("History content") },
                        settingsContent = { Text("Settings content") },
                    )
                }
            }

            assertClose(selectedColor, centerPixel("nav-live"))
            val idle = centerPixel("nav-history")
            assertTrue(abs(idle.red - selectedColor.red) > 0.05f || abs(idle.green - selectedColor.green) > 0.05f)
        }
    }

    @Test
    fun `settings tab shows notification count when an update is available`() = runComposeUiTest {
        setContent {
            WatcherTheme {
                AppScaffold(
                    settingsNotificationCount = 1,
                    liveContent = { Text("Live") },
                    historyContent = { Text("History") },
                    settingsContent = { Text("Settings") },
                )
            }
        }

        onNodeWithText("Settings (1)").assertExists()
    }

    @Test
    fun `header shows mcp stopped status by default`() = runComposeUiTest {
        setContent {
            WatcherTheme {
                AppScaffold(
                    liveContent = { Text("Live") },
                    historyContent = { Text("History") },
                    settingsContent = { Text("Settings") },
                )
            }
        }

        onNodeWithContentDescription("MCP stopped").assertExists()
    }

    @Test
    fun `header shows active mcp statuses`() = runComposeUiTest {
        listOf(
            McpUiState.Starting to "MCP starting",
            McpUiState.Running("http://127.0.0.1:17333/mcp") to "MCP running",
            McpUiState.Failed("Port already in use") to "MCP failed",
        ).forEach { (state, contentDescription) ->
            setContent {
                WatcherTheme {
                    AppScaffold(
                        mcpState = state,
                        liveContent = { Text("Live") },
                        historyContent = { Text("History") },
                        settingsContent = { Text("Settings") },
                    )
                }
            }

            onNodeWithContentDescription(contentDescription).assertExists()
        }
    }

    private fun androidx.compose.ui.test.SemanticsNodeInteractionsProvider.centerPixel(tag: String): Color {
        val image = onNodeWithTag(tag).captureToImage()
        return image.toPixelMap()[image.width / 2, image.height / 2]
    }

    private fun assertClose(expected: Color, actual: Color) {
        assertTrue(abs(expected.red - actual.red) < 0.02f)
        assertTrue(abs(expected.green - actual.green) < 0.02f)
        assertTrue(abs(expected.blue - actual.blue) < 0.02f)
    }
}
