package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.runComposeUiTest
import androidx.compose.ui.unit.dp
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import io.github.cdsap.daemonitor.application.HostContext
import io.github.cdsap.daemonitor.domain.model.PlatformMetric
import io.github.cdsap.daemonitor.domain.model.ResourceConstraints
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

@OptIn(ExperimentalTestApi::class)
class HostContextFieldsTest {
    @Test
    fun `host rendering keeps categories and wrapped provenance visible at compact widths`() = runComposeUiTest {
        mainClock.autoAdvance = false
        var width by mutableStateOf(320)
        val host = HostContext(100, 8, 0.0, 1048576, 2097152, "host",
            PlatformMetric("critical", "available", 100, "sysctl:kern.memorystatus_vm_pressure_level"),
            PlatformMetric("heavy", "available", 100, "notify:thermalpressurelevel"),
        )
        setContent {
            WatcherTheme {
                Column(Modifier.size(width = width.dp, height = 700.dp)) { HostContextFields(host) }
            }
        }
        for (size in listOf(320, 720)) {
            width = size
            waitForIdle()
            for (text in listOf("critical", "heavy", "sysctl:kern.memorystatus_vm_pressure_level", "notify:thermalpressurelevel", "Thermal state observed")) {
                onNodeWithText(text).assertIsDisplayed()
            }
        }
    }

    @Test
    fun `host categories age independently and missing values retain availability`() {
        val host = HostContext(100_000, 8, 0.0, 1048576, 2097152, "host",
            PlatformMetric("critical", "available", 100_000, "sysctl"),
            PlatformMetric("heavy", "available", 1_000, "notify"),
        )
        val rows = hostContextRows(host, 100_000).toMap()
        assertEquals("host", rows["Scope"])
        assertEquals("0.0%", rows["Host CPU"])
        assertEquals("1 / 2 MB", rows["Host memory"])
        assertEquals("critical", rows["Memory pressure"])
        assertTrue(rows.getValue("Memory pressure observed").startsWith("fresh · 1970-"))
        assertTrue(rows.getValue("Thermal state observed").startsWith("stale · 1970-"))
        assertEquals("notify", rows["Thermal state source"])
        assertTrue(hostContextRows(host, 160_001).toMap().getValue("Memory pressure observed").startsWith("stale"))
        assertTrue(hostContextRows(host, 160_000).toMap().getValue("Memory pressure observed").startsWith("fresh"))
        for (state in listOf("unsupported", "probe_failed", "not_collected")) {
            val missing = host.copy(memoryPressure = PlatformMetric("normal", state, source = "probe"), thermalState = PlatformMetric())
            val unavailable = hostContextRows(missing, 100_000).toMap()
            assertEquals(state, unavailable["Memory pressure"])
            assertEquals("probe", unavailable["Memory pressure source"])
            assertEquals("observation unavailable", unavailable["Memory pressure observed"])
            assertEquals("not_collected", unavailable["Thermal state"])
        }
    }

    @Test
    fun `resource constraints keep cgroup scope units zero and unsupported distinct`() {
        val rows = resourceConstraintRows(ResourceConstraints("linux_cgroup",
            PlatformMetric(1.5, "available", source = "cgroup_v2"),
            PlatformMetric(0, "available", source = "cgroup_v2"),
        )).toMap()
        assertEquals("linux_cgroup", rows["Constraint scope"])
        assertEquals("1.5 cores", rows["CPU quota"])
        assertEquals("0 MB", rows["Memory limit"])
        assertEquals("cgroup_v2", rows["CPU quota source"])
        assertEquals("unsupported", resourceConstraintRows(ResourceConstraints("process",
            cpuQuotaCores = PlatformMetric(0.0, "unsupported"),
        )).toMap()["CPU quota"])
    }
}
