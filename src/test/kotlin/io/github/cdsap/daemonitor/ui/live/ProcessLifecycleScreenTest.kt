package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.runComposeUiTest
import androidx.compose.ui.unit.dp
import io.github.cdsap.daemonitor.application.ProcessLifecycleLane
import io.github.cdsap.daemonitor.application.ProcessTimeline
import io.github.cdsap.daemonitor.application.ProcessTimelineQuery
import io.github.cdsap.daemonitor.application.ProcessTimelineRelationship
import io.github.cdsap.daemonitor.application.ProcessTimelineEvent
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import kotlin.test.Test
import kotlin.test.assertEquals

@OptIn(ExperimentalTestApi::class)
class ProcessLifecycleScreenTest {
    @Test
    fun `busy lane pages retained events without dropping access to evidence`() = runComposeUiTest {
        val timeline = ProcessTimeline(
            query = ProcessTimelineQuery(hostId = "h", sinceMs = 50, untilMs = 300),
            lanes = listOf(ProcessLifecycleLane(
                "h:42:10", "h", 42, 10, "GRADLE_DAEMON", "GRADLE", 100, 120, null, "active",
                emptyList(), (100L..120L).map { ProcessTimelineEvent(it, "process.configuration_observed", 1, "h:42:10", 42, "GRADLE_DAEMON", "process_poll") },
            )), limitations = emptyList(),
        )
        setContent {
            WatcherTheme {
                Box(Modifier.size(900.dp, 800.dp)) {
                    ProcessLifecycleScreen(ProcessLifecycleState(timeline = timeline)) {}
                }
            }
        }
        val last = "120 · process.configuration_observed · GRADLE_DAEMON · process_poll"
        onNodeWithText(last).assertDoesNotExist()
        onNodeWithText("Next Events").performScrollTo().performClick()
        onNodeWithText(last).assertExists()
        onNodeWithText("Previous Events").performScrollTo().performClick()
        onNodeWithText(last).assertDoesNotExist()
    }

    @Test
    fun `lifecycle lanes show incarnation identity observation times and ambiguous sessions`() = runComposeUiTest {
        val requests = mutableListOf<ProcessLifecycleFilter>()
        val timeline = ProcessTimeline(
            query = ProcessTimelineQuery(hostId = "h", sinceMs = 50, untilMs = 300),
            lanes = listOf(ProcessLifecycleLane(
                "h:42:10", "h", 42, 10, "GRADLE_DAEMON", "GRADLE", 100, 120, 200, "disappeared",
                listOf(ProcessTimelineRelationship("a", "gradle", "ambiguous"), ProcessTimelineRelationship("b", "gradle", "ambiguous")), emptyList(),
            )), limitations = listOf("intervals_between_observations_unknown"),
        )
        setContent {
            WatcherTheme {
                Box(Modifier.size(900.dp, 800.dp)) {
                    ProcessLifecycleScreen(ProcessLifecycleState(timeline = timeline), requests::add)
                }
            }
        }
        onNodeWithTag("lifecycle-h:42:10").assertIsDisplayed()
        onNodeWithText("OS created 10 · first observed 100 · last observed 120").assertIsDisplayed()
        onNodeWithText("Disappearance detected 200 (exact exit unknown)").assertIsDisplayed()
        onNodeWithText("Session a · ambiguous · gradle").assertIsDisplayed()
        onNodeWithText("Session b · ambiguous · gradle").assertIsDisplayed()
        onNodeWithText("Incarnation ID").performTextInput("h:42:10")
        onNodeWithText("Refresh").performClick()
        assertEquals("h:42:10", requests.last().instanceId)
    }
}
