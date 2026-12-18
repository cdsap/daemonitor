package io.github.cdsap.daemonitor.ui.live

import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.runSkikoComposeUiTest
import androidx.compose.ui.unit.Density
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.LiveJvmHeap
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import io.github.cdsap.daemonitor.ui.settings.LocalJvmAccess
import io.github.cdsap.daemonitor.ui.settings.GradleAccess
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.assertTextEquals
import io.github.cdsap.daemonitor.coreipc.wireGoCore
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonObject
import io.github.cdsap.daemonitor.store.WatcherDatabase
import java.nio.file.Files
import kotlin.test.assertEquals
import kotlin.test.Test

@OptIn(ExperimentalTestApi::class)
class ProcessVisualScreenUiTest {

    @Test
    fun `overflow strips show scrollbars and reach the last process and legend at default window size`() =
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            val types = listOf(ProcessType.GRADLE_DAEMON, ProcessType.BAZEL_SERVER, ProcessType.KOTLIN_DAEMON)
            val processes = (0 until 12).map { index ->
                process(
                    pid = 100L + index, type = types[index % types.size], project = "checkout-$index",
                    rss = 1024L - index, heap = 4096, used = 700, cpu = 24.0,
                )
            }
            setContent {
                WatcherTheme { ProcessVisualScreen(liveState(processes, timelineFor(processes))) }
            }
            onNodeWithTag("visual-process-scrollbar").assertIsDisplayed()
            onNodeWithTag("visual-legend-scrollbar").assertIsDisplayed()
            onNodeWithTag("visual-process-strip").performSemanticsAction(SemanticsActions.ScrollBy) {
                it(100_000f, 0f)
            }
            mainClock.advanceTimeBy(1_000)
            waitForIdle()
            mainClock.advanceTimeBy(1_000)
            onNodeWithTag("visual-process-111").assertIsDisplayed().performClick()
            onNodeWithText("PID 111 · RSS 1013 MB", substring = true).assertExists()
            onNodeWithTag("visual-legend-strip").performSemanticsAction(SemanticsActions.ScrollBy) {
                it(100_000f, 0f)
            }
            mainClock.advanceTimeBy(1_000)
            waitForIdle()
            mainClock.advanceTimeBy(1_000)
            onNodeWithText("Kotlin daemon · checkout-11 · PID 111 · Heap limit")
                .assertIsDisplayed().assertIsSelected()
        }

    @Test
    fun `process strip hides scrollbar when all chips fit`() = runVisualUiTest {
        val processes = listOf(
            process(100, ProcessType.GRADLE_DAEMON, "checkout", 1024, 4096, 700, 24.0),
        )
        setContent {
            WatcherTheme { ProcessVisualScreen(liveState(processes, timelineFor(processes))) }
        }
        onNodeWithTag("visual-process-strip").assertIsDisplayed()
        onNodeWithTag("visual-process-scrollbar").assertDoesNotExist()
    }

    @Test
    fun `visual screen renders memory mode timeline without tile strip`() = runVisualUiTest {
        val processes = listOf(
            process(pid = 100, type = ProcessType.GRADLE_DAEMON, project = "checkout", rss = 1024, heap = 4096, used = 700, cpu = 24.0),
            process(pid = 101, type = ProcessType.GRADLE_WORKER, project = "checkout", rss = 512, heap = null, used = null, cpu = 64.0),
        )

        setContent {
            WatcherTheme {
                ProcessVisualScreen(liveState(processes, timelineFor(processes)))
            }
        }

        onNodeWithText("Process visualizer").assertExists()
        onNodeWithTag("visual-dashboard").assertExists()
        onNodeWithTag("visual-metric-mode").assertExists()
        onNodeWithTag("visual-mode-memory").assertExists()
        onNodeWithText("RSS & Heap").assertDoesNotExist()
        onNodeWithText("SELECTED HEAP USED").assertDoesNotExist()
        onNodeWithText("SELECTED HEAP LIMIT").assertDoesNotExist()
        onNodeWithText("Overall RSS").assertDoesNotExist()
        onNodeWithText("Memory by process").assertDoesNotExist()
        onNodeWithText("Process inspector").assertDoesNotExist()
        onNodeWithText("Total 1536 MB RSS · 2 processes").assertExists()
        onNodeWithText("Total RSS").assertExists()
        onNodeWithText("Total heap used").assertExists()
        onNodeWithText("Total heap limit").assertExists()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · RSS").onFirst().assertExists()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · Heap used").onFirst().assertExists()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · Heap limit").onFirst().assertExists()
        onAllNodesWithText("Gradle worker · checkout · PID 101 · RSS").onFirst().assertExists()
        onNodeWithTag("visual-selected-vitals").assertExists()
        onNodeWithTag("visual-process-strip").assertExists()
    }

    @Test
    fun `visual RSS total uses current processes before timeline samples arrive`() = runVisualUiTest {
        val processes = listOf(
            process(100, ProcessType.GRADLE_DAEMON, "checkout", 1024, 4096, 700, 24.0),
            process(101, ProcessType.GRADLE_WORKER, "checkout", 512, null, null, 64.0),
        )
        setContent {
            WatcherTheme { ProcessVisualScreen(liveState(processes, emptyList())) }
        }
        onNodeWithText("Total 1536 MB RSS · 2 processes").assertExists()
    }

    @Test
    fun `metric mode switch shows io series instead of memory totals`() = runVisualUiTest {
        val processes = listOf(
            process(pid = 100, type = ProcessType.GRADLE_DAEMON, project = "checkout", rss = 1024, heap = 4096, used = 700, cpu = 24.0),
        )
        val timeline = timelineFor(processes).map { sample ->
            sample.copy(
                extendedByPid = mapOf(
                    100L to ProcessMetricSample(readBytes = sample.atMs * 8, writeBytes = sample.atMs, threadCount = 42, startTimeMs = 100),
                ),
            )
        }

        setContent {
            WatcherTheme {
                ProcessVisualScreen(liveState(processes, timeline))
            }
        }

        onNodeWithTag("visual-mode-io").performClick()
        onNodeWithTag("visual-mode-io").assertExists()
        onNodeWithText("Total RSS").assertDoesNotExist()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · Logical read").onFirst().assertExists()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · Logical write").onFirst().assertExists()
    }

    @Test
    fun `captured macOS workload reaches live and retained Visual disk rates`() = runVisualUiTest {
        // Captured on macOS with proc_pid_rusage v4 and two 32 MiB F_NOCACHE read/write
        // passes. Counters/timestamps are real; identity, type and RSS are sanitized fixture data.
        val fixture = javaClass.getResourceAsStream("/io/macos-disk-io.ndjson")!!
            .bufferedReader().use { it.readLines() }
        var now = 0L
        val live = LiveViewModel(clockMs = { now })
        val retained = VisualTimelineViewModel()
        val request = retained.selectRange(VisualTimeRange.ONE_HOUR)!!
        val directory = Files.createTempDirectory("disk-io-visual-")
        val snapshots = fixture.map { json ->
            val source = wireGoCore(
                coreSocket = directory,
                databasePath = directory.resolve("watcher.db"),
                defaultDatabase = directory.resolve("watcher.db"),
                fetch = { _, endpoint ->
                    if (endpoint == "/v1/health") {
                        """{"host_id":"fixture-host","core_instance_id":"fixture-instance","storage_id":"fixture-storage"}"""
                    } else {
                        json
                    }
                },
            ).processSource!!
            (Json.parse(json) as JsonObject).long("sampled_at_ms")!! to source.currentProcesses()
        }
        try {
            WatcherDatabase.open(directory.resolve("watcher.db")).use { db ->
                snapshots.forEach { (at, processes) ->
                    now = at
                    live.onPoll(processes)
                    processes.forEach { db.save(it, at) }
                }
                retained.onSamples(request, VisualTimeRange.ONE_HOUR, db.samplesInRange(0, now))
            }
        } finally {
            directory.toFile().deleteRecursively()
        }
        val processes = snapshots.last().second
        fun chart(samples: List<RssTimelineSample>) = VisualChartModel.forMode(
            VisualChartModel.timelineChart(samples, processes), VisualMetricMode.IO,
        )
        val liveChart = chart(live.state.value.rssTimeline)
        val retainedChart = chart(retained.state.value.samples)
        assertEquals(liveChart, retainedChart)
        assertEquals(2, retainedChart.series.size)
        retainedChart.series.forEach { series ->
            assertEquals(listOf(null, 1_242_756_740L, 1_525_201_454L),
                retainedChart.points.map { retainedChart.value(it, series) })
        }
        setContent {
            WatcherTheme { ProcessVisualScreen(liveState(processes, retained.state.value.samples)) }
        }
        onNodeWithTag("visual-mode-io").performClick()
        onAllNodesWithText("Disk read", substring = true).onFirst().assertExists()
        onAllNodesWithText("Disk write", substring = true).onFirst().assertExists()
        onAllNodesWithText("B/s", substring = true).onFirst().assertExists()
        onAllNodesWithText("Logical read", substring = true).assertCountEquals(0)
    }

    @Test
    fun `metric mode switch shows cpu series when samples include cpu`() = runVisualUiTest {
        val processes = listOf(
            process(pid = 100, type = ProcessType.GRADLE_DAEMON, project = "checkout", rss = 1024, heap = 4096, used = 700, cpu = 24.0),
        )
        val timeline = timelineFor(processes).map { sample ->
            sample.copy(
                extendedByPid = mapOf(
                    100L to ProcessMetricSample(cpuPercent = 24L),
                ),
            )
        }

        setContent {
            WatcherTheme {
                ProcessVisualScreen(liveState(processes, timeline))
            }
        }

        onNodeWithTag("visual-mode-cpu").performClick()
        onNodeWithTag("visual-mode-cpu").assertExists()
        onNodeWithText("Total RSS").assertDoesNotExist()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · CPU").onFirst().assertExists()
    }

    @Test
    fun `Store visual labels estimates and omits missing heap and limit`() = runVisualUiTest {
        val processes = listOf(
            process(100, ProcessType.GRADLE_DAEMON, "checkout", 1024, 4096, 700, 24.0),
            process(101, ProcessType.KOTLIN_DAEMON, "compiler", 768, null, null, 12.0),
        )
        setContent {
            WatcherTheme {
                CompositionLocalProvider(LocalJvmAccess provides GradleAccess("Connected", true)) {
                    ProcessVisualScreen(liveState(processes, timelineFor(processes)))
                }
            }
        }
        onNodeWithTag("visual-selected-vitals").assertTextEquals("PID 100 · RSS 1024 MB · Heap ~700 MB · Limit 4096 MB")
        onNodeWithTag("visual-process-101").performClick()
        onNodeWithTag("visual-selected-vitals").assertTextEquals("PID 101 · RSS 768 MB")
    }

    @Test
    fun `selecting process strip updates selected vitals`() = runVisualUiTest {
        val processes = listOf(
            process(pid = 100, type = ProcessType.GRADLE_DAEMON, project = "checkout", rss = 1024, heap = 4096, used = 700, cpu = 24.0),
            process(pid = 101, type = ProcessType.KOTLIN_DAEMON, project = "design-system", rss = 768, heap = 1536, used = 400, cpu = 12.0),
        )

        setContent {
            WatcherTheme {
                ProcessVisualScreen(liveState(processes, timelineFor(processes)))
            }
        }

        // Default selection is the highest-RSS process (Gradle daemon · 4096 MB limit).
        onNodeWithText("PID 100 · RSS 1024 MB · Heap 700 MB · Limit 4096 MB", substring = true).assertExists()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · RSS").onFirst().assertIsSelected()
        onAllNodesWithText("Kotlin daemon · design-system · PID 101 · RSS").onFirst().assertIsNotSelected()
        onNodeWithTag("visual-process-101").performClick()
        onNodeWithText("PID 101 · RSS 768 MB · Heap 400 MB · Limit 1536 MB", substring = true).assertExists()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · RSS").onFirst().assertIsNotSelected()
        onAllNodesWithText("Kotlin daemon · design-system · PID 101 · RSS").onFirst().assertIsSelected()
        onNodeWithText("Process inspector").assertDoesNotExist()
    }

    @Test
    fun `live selection is initially selected in visual`() = runVisualUiTest {
        val processes = listOf(
            process(pid = 100, type = ProcessType.GRADLE_DAEMON, project = "checkout", rss = 1024, heap = 4096, used = 700, cpu = 24.0),
            process(pid = 101, type = ProcessType.KOTLIN_DAEMON, project = "design-system", rss = 768, heap = 1536, used = 400, cpu = 12.0),
        )

        setContent {
            WatcherTheme {
                ProcessVisualScreen(
                    liveState(processes, timelineFor(processes)).copy(
                        detail = DetailState.Selected(processes[1]),
                    ),
                )
            }
        }

        onNodeWithText("PID 101 · RSS 768 MB · Heap 400 MB · Limit 1536 MB", substring = true).assertExists()
        onAllNodesWithText("Kotlin daemon · design-system · PID 101 · RSS").onFirst().assertIsSelected()
        onAllNodesWithText("Gradle daemon · checkout · PID 100 · RSS").onFirst().assertIsNotSelected()
    }

    @Test
    fun `visual screen preserves empty state`() = runVisualUiTest {
        setContent {
            WatcherTheme {
                ProcessVisualScreen(LiveUiState(processes = emptyList(), isLoading = false, isEmpty = true))
            }
        }

        onNodeWithText("No Gradle processes are running right now.").assertExists()
        onNodeWithText("Memory").assertDoesNotExist()
        onNodeWithTag("visual-dashboard").assertDoesNotExist()
    }

    @Test
    fun `range control switches to retained samples and preserves process selection`() = runVisualUiTest {
        val processes = listOf(
            process(pid = 100, type = ProcessType.GRADLE_DAEMON, project = "checkout", rss = 1024, heap = 4096, used = 700, cpu = 24.0),
            process(pid = 101, type = ProcessType.KOTLIN_DAEMON, project = "design-system", rss = 768, heap = 1536, used = 400, cpu = 12.0),
        )
        val visualState = androidx.compose.runtime.mutableStateOf(VisualTimelineState())

        setContent {
            WatcherTheme {
                ProcessVisualScreen(
                    state = liveState(processes, timelineFor(processes)),
                    visualState = visualState.value,
                    onTimeRange = { range ->
                        visualState.value = VisualTimelineState(
                            range = range,
                            isLoading = range != VisualTimeRange.LIVE,
                        )
                    },
                )
            }
        }

        onNodeWithTag("visual-process-101").performClick()
        onNodeWithText("PID 101 · RSS 768 MB · Heap 400 MB · Limit 1536 MB", substring = true).assertExists()
        onNodeWithText("15m").performClick()
        onNodeWithText("Loading retained process samples...").assertExists()
        visualState.value = VisualTimelineState(
            range = VisualTimeRange.FIFTEEN_MINUTES,
            samples = timelineFor(processes),
        )

        onNodeWithText("PID 101 · RSS 768 MB · Heap 400 MB · Limit 1536 MB", substring = true).assertExists()
        onAllNodesWithText("Kotlin daemon · design-system · PID 101 · RSS").onFirst().assertExists()
    }

    @Test
    fun `empty retained range shows explicit empty state`() = runVisualUiTest {
        setContent {
            WatcherTheme {
                ProcessVisualScreen(
                    state = LiveUiState(processes = emptyList(), isLoading = false, isEmpty = true),
                    visualState = VisualTimelineState(range = VisualTimeRange.ONE_HOUR),
                    onTimeRange = {},
                )
            }
        }

        onNodeWithText("Live").assertExists()
        onNodeWithText("15m").assertExists()
        onNodeWithText("1h").assertExists()
        onNodeWithText("No retained process samples in the selected range.").assertExists()
    }

    private fun runVisualUiTest(block: androidx.compose.ui.test.SkikoComposeUiTest.() -> Unit) =
        runSkikoComposeUiTest(Size(1400f, 900f), Density(1f)) {
            // Keep the Compose clock paused: VisualDashboard hosts a 30s refresh loop.
            mainClock.autoAdvance = false
            block()
        }

    private fun liveState(
        processes: List<GradleProcess>,
        rssTimeline: List<RssTimelineSample> = emptyList(),
    ) = LiveUiState(
        processes = processes,
        summary = LiveSummary(
            activeProcessCount = processes.size,
            totalRssMb = processes.sumOf { it.rssMemoryMb },
            highestMemoryPid = processes.maxByOrNull { it.rssMemoryMb }?.pid,
            activeProjectCount = processes.mapNotNull { it.projectPath }.distinct().size,
        ),
        isLoading = false,
        isEmpty = processes.isEmpty(),
        rssTimeline = rssTimeline,
    )

    private fun timelineFor(processes: List<GradleProcess>): List<RssTimelineSample> {
        val byPid = processes.associate { it.pid to it.rssMemoryMb }
        val heapLimitByPid = processes.mapNotNull { process ->
            process.maxHeapMb?.let { heap -> process.pid to heap }
        }.toMap()
        val heapUsedByPid = processes.mapNotNull { process ->
            process.liveHeap?.takeIf { it.available }?.usedMb?.let { used -> process.pid to used }
        }.toMap()
        val total = processes.sumOf { it.rssMemoryMb }
        val end = 1_700_000_060_000
        return listOf(
            RssTimelineSample(
                atMs = end - 20_000,
                totalRssMb = total - 100,
                byPid = byPid,
                heapLimitByPid = heapLimitByPid,
                heapUsedByPid = heapUsedByPid,
            ),
            RssTimelineSample(
                atMs = end,
                totalRssMb = total,
                byPid = byPid,
                heapLimitByPid = heapLimitByPid,
                heapUsedByPid = heapUsedByPid,
            ),
        )
    }

    private fun process(
        pid: Long,
        type: ProcessType,
        project: String,
        rss: Long,
        heap: Long?,
        used: Long?,
        cpu: Double,
    ) = GradleProcess(
        pid = pid,
        parentPid = 1,
        type = type,
        commandLine = "java -Xmx${heap ?: 512}m $project",
        workingDirectory = "/workspace/$project",
        projectPath = "/workspace/$project",
        cpuPercent = cpu,
        rssMemoryMb = rss,
        maxHeapMb = heap,
        minHeapMb = null,
        gc = "G1",
        startTimeMs = 1_700_000_000_000,
        status = "RUNNING",
        liveHeap = used?.let {
            LiveJvmHeap(
                usedMb = it,
                committedMb = it + 64,
                maxMb = heap,
                sampledAtMs = 1_700_000_000_000,
                available = true,
            )
        },
    )
}
