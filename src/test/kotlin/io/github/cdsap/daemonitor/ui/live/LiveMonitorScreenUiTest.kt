package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.hasAnyChild
import androidx.compose.ui.test.hasAnySibling
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onParent
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.requestFocus
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.test.runComposeUiTest
import androidx.compose.ui.test.runSkikoComposeUiTest
import androidx.compose.ui.test.swipeUp
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import io.github.cdsap.daemonitor.domain.LiveMetricLabels
import io.github.cdsap.daemonitor.domain.displayProjectLabel
import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.LifecycleGap
import io.github.cdsap.daemonitor.application.LifecycleLane
import io.github.cdsap.daemonitor.application.LifecycleSnapshot
import io.github.cdsap.daemonitor.application.ProcessDiagnostic
import java.nio.file.Path
import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.Source
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.JvmJitMetrics
import io.github.cdsap.daemonitor.domain.model.JvmMemoryPool
import io.github.cdsap.daemonitor.domain.model.JvmRawValue
import io.github.cdsap.daemonitor.domain.model.LiveJvmHeap
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.persistence.AppearancePreference
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import io.github.cdsap.daemonitor.ui.settings.GradleAccess
import io.github.cdsap.daemonitor.ui.settings.LocalJvmAccess
import io.github.cdsap.daemonitor.withStoreCounters
import androidx.compose.runtime.CompositionLocalProvider
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalTestApi::class)
class LiveMonitorScreenUiTest {
    @Test
    fun `Store inspector explains missing samples and preserves real zero readings`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val daemon = sampleProcess().copy(javaRuntimeVersion = null)
        var access by mutableStateOf(GradleAccess("Off", false))
        var row by mutableStateOf(daemon)
        setContent {
            WatcherTheme {
                CompositionLocalProvider(LocalJvmAccess provides access) {
                    LiveMonitorScreen(
                        LiveUiState(processes = listOf(row), detail = DetailState.Selected(row), isLoading = false, isEmpty = false),
                        onSelect = {},
                    )
                }
            }
        }
        onNodeWithText("Diagnostics").assertDoesNotExist()
        onNodeWithText("Heap committed").assertDoesNotExist()
        onNodeWithText("Enable JVM monitoring in Settings", substring = true).assertExists()
        access = GradleAccess("Connected", true)
        onNodeWithTag("process-detail-tab-jvm").performClick()
        onNodeWithText("No readable G1 counters", substring = true).assertExists()
        onNodeWithText("Java runtime").assertDoesNotExist()
        row = daemon.copy(gc = "Parallel").withStoreCounters { _, _ ->
            longArrayOf(-1, 4194304, 0, 0, 0, 0, 1000, -1, -1)
        }
        onNodeWithText("Parallel GC can report stale", substring = true).assertExists()
        onNodeWithText("4 MB").assertExists()
        row = daemon.withStoreCounters { _, _ -> longArrayOf(0, 4194304, 0, 0, 0, 0, 1000, -1, -1) }
        onNodeWithText("Heap estimate").assertExists()
        onNodeWithText("~0 MB").assertExists()
        onNodeWithText("YGCT (S)").assertExists()
        onNode(hasText("0 MB") and hasAnySibling(hasText("Heap estimate"))).assertExists()
    }

    @Test
    fun `unselected daemon log metadata and status do not overlap`() = runComposeUiTest {
        mainClock.autoAdvance = false
        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 900.dp, height = 600.dp)) {
                    LiveMonitorScreen(LiveUiState(processes = listOf(sampleProcess()), isLoading = false, isEmpty = false), onSelect = {})
                }
            }
        }
        val version = onNodeWithText("Gradle version", useUnmergedTree = true).fetchSemanticsNode().boundsInRoot
        val path = onNodeWithText("Log path", useUnmergedTree = true).fetchSemanticsNode().boundsInRoot
        val status = onNodeWithText("Select a Gradle daemon to see its daemon log.", substring = true)
        status.assertIsDisplayed()
        assertTrue(version.height > 0f && path.height > 0f)
        assertTrue(version.bottom <= path.top, "Metadata rows must not overlap")
        assertTrue(path.bottom <= status.fetchSemanticsNode().boundsInRoot.top, "Status must follow metadata")
    }

    @Test
    fun `available daemon log metadata and body do not overlap`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess()
        val log = DaemonLog(process.pid, "9.6.1", Path.of("/tmp/daemon-${process.pid}.out.log"))
        val state = LiveUiState(
            processes = listOf(process), detail = DetailState.Selected(process), daemonLog = log,
            tailState = LogTailState.Available(listOf("daemon log regression line")), isLoading = false, isEmpty = false,
        )
        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 900.dp, height = 600.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }
        val version = onNodeWithText("Gradle version", useUnmergedTree = true).fetchSemanticsNode().boundsInRoot
        val path = onNodeWithText("Log path", useUnmergedTree = true).fetchSemanticsNode().boundsInRoot
        onNodeWithText("9.6.1").assertIsDisplayed()
        onNodeWithText(log.path.toString()).assertIsDisplayed()
        val body = onNodeWithText("daemon log regression line")
        body.assertIsDisplayed()
        assertTrue(version.height > 0f && path.height > 0f)
        assertTrue(version.bottom <= path.top, "Metadata rows must not overlap")
        val pathValue = onNodeWithText(log.path.toString()).fetchSemanticsNode().boundsInRoot
        assertTrue(maxOf(path.bottom, pathValue.bottom) <= body.fetchSemanticsNode().boundsInRoot.top, "Log body must follow metadata")
    }

    @Test
    fun `JVM pools and compilation appear only when metrics are available`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val empty = sampleProcess(type = ProcessType.JAVA_GRADLE_RELATED)
        val populated = empty.copy(
            memoryPools = listOf(JvmMemoryPool(
                "Eden", "jstat", JvmRawValue(0.0, "K"), null, null,
            )),
            codeCache = listOf(JvmMemoryPool(
                "CodeHeap", "jcmd", JvmRawValue(2.0, "M"), null, JvmRawValue(120.0, "M"), JvmRawValue(3.0, "M"),
            )),
            jit = JvmJitMetrics(0, null, null, 1.25),
        )
        var selected by mutableStateOf(empty)
        setContent {
            WatcherTheme {
                LiveMonitorScreen(LiveUiState(processes = listOf(selected), detail = DetailState.Selected(selected),
                    isLoading = false, isEmpty = false), onSelect = {})
            }
        }
        onNodeWithTag("process-detail-tab-jvm").performClick()
        onNodeWithText("JVM pools and compilation").assertDoesNotExist()
        selected = populated
        waitForIdle()
        onNodeWithText("JVM pools and compilation").assertExists()
        onNodeWithText("Eden").assertExists()
        onNodeWithText("used 0.0 K · committed unavailable · max unavailable").assertExists()
        onNodeWithText("Code cache · CodeHeap").assertExists()
        onNodeWithText("used 2.0 M · committed unavailable · max 120.0 M · peak 3.0 M").assertExists()
        onNodeWithText("0 compiled, 1.250 s compilation time").assertExists()
    }

    @Test
    fun `inspector switches categories and retains identity with daemon only tab`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val daemon = sampleProcess()
        var state by mutableStateOf(LiveUiState(processes = listOf(daemon), detail = DetailState.Selected(daemon), isLoading = false, isEmpty = false))
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }
        onNodeWithTag("process-detail-vitals").assertExists()
        onNodeWithText("Virtual memory").assertExists()
        onNodeWithText("Working dir").assertDoesNotExist()
        onNodeWithTag("process-detail-tab-overview").assertIsSelected()
        onNodeWithTag("process-detail-tab-jvm").assertIsNotSelected()
        onNodeWithTag("process-detail-tab-jvm").performClick()
        onNodeWithTag("process-detail-tab-jvm").assertIsSelected()
        onNodeWithTag("process-detail-tab-overview").assertIsNotSelected()
        onNodeWithText("Java runtime").assertExists()
        onNodeWithText("Virtual memory").assertDoesNotExist()
        onNodeWithTag("process-detail-tab-os-io").performClick()
        onNodeWithText("Threads").assertExists()
        onNodeWithText("Read operations").assertExists()
        onNodeWithTag("process-detail-tab-process").performClick()
        onNodeWithText("Working dir").assertExists()
        onNodeWithText("Command line").assertExists()
        onNodeWithTag("process-detail-vitals").assertExists()
        onNodeWithTag("process-detail-tab-gradle").performClick()
        onNodeWithText("Recent builds").assertExists()
        val worker = daemon.copy(type = ProcessType.GRADLE_WORKER)
        state = state.copy(processes = listOf(worker), detail = DetailState.Selected(worker))
        onNodeWithTag("process-detail-tab-gradle").assertDoesNotExist()
        onNodeWithText("Virtual memory").assertExists()
    }

    @Test
    fun `inspector keeps selected tab across live metric updates for the same pid`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val first = sampleProcess(pid = 42, rssMemoryMb = 256)
        var state by mutableStateOf(
            LiveUiState(processes = listOf(first), detail = DetailState.Selected(first), isLoading = false, isEmpty = false),
        )
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        onNodeWithTag("process-detail-tab-jvm").performClick()
        onNodeWithTag("process-detail-tab-jvm").assertIsSelected()
        onNodeWithText("Java runtime").assertExists()

        val refreshed = first.copy(rssMemoryMb = 512, cpuPercent = 18.0)
        state = state.copy(processes = listOf(refreshed), detail = DetailState.Selected(refreshed))
        waitForIdle()

        onNodeWithTag("process-detail-tab-jvm").assertIsSelected()
        onNodeWithTag("process-detail-tab-overview").assertIsNotSelected()
        onNodeWithText("Java runtime").assertExists()
        onNodeWithTag("process-detail-vitals").assertTextEquals("RSS 512 MB · CPU 18% · Heap n/a")
    }

    @Test
    fun `native memory details show measurements and unavailable values`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess().copy(
            proportionalBytes = 123,
            privateCommittedBytes = 0,
            physicalFootprintBytes = 1024,
            peakResidentBytes = 1048576,
        )
        var selected by mutableStateOf(process)
        setContent {
            WatcherTheme {
                LiveMonitorScreen(
                    LiveUiState(processes = listOf(selected), detail = DetailState.Selected(selected), isLoading = false, isEmpty = false),
                    onSelect = {},
                )
            }
        }

        val rows = listOf(
            "Proportional (PSS)" to "123 B",
            "Private committed" to "0 B",
            "Physical footprint" to "1.0 KB",
            "Peak resident" to "1.0 MB",
        )
        rows.forEach { (label, value) ->
            onNode(hasAnyChild(hasText(label)) and hasAnyChild(hasText(value)), useUnmergedTree = true).assertExists()
        }

        selected = sampleProcess()
        rows.forEach { (label, _) ->
            onNode(hasAnyChild(hasText(label)) and hasAnyChild(hasText("unavailable")), useUnmergedTree = true).assertExists()
        }
    }

    @Test
    fun `daemon log metadata displays values and explicit missing state only for Gradle daemons`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val daemon = sampleProcess()
        val logPath = Path.of("/tmp/daemon-4321.out.log")
        var state by mutableStateOf(LiveUiState(
            processes = listOf(daemon), detail = DetailState.Selected(daemon),
            daemonLog = DaemonLog(daemon.pid, "8.14.3", logPath),
            tailState = LogTailState.Available(listOf("tail line")), isLoading = false, isEmpty = false,
        ))
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }
        onNodeWithText("Gradle version").assertExists()
        onNodeWithText("8.14.3").assertExists()
        onNodeWithText(logPath.toString()).assertExists()
        onNodeWithText("tail line").assertExists()
        state = state.copy(daemonLog = null)
        assertEquals(2, onAllNodesWithText("Unavailable").fetchSemanticsNodes().size)
        val worker = daemon.copy(type = ProcessType.GRADLE_WORKER)
        state = state.copy(processes = listOf(worker), detail = DetailState.Selected(worker))
        onNodeWithText("Gradle version").assertDoesNotExist()
        onNodeWithText("Log path").assertDoesNotExist()
    }

    @Test
    fun `bazel server selection shows metadata worker rollup live log tail and honest empty state without gradle log`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val bazel = sampleProcess(
            pid = 30030,
            type = ProcessType.BAZEL_SERVER,
            commandLine = "java -jar /x/A-server.jar --product_name=Bazel --workspace_directory=/tmp/ws",
            projectPath = "/tmp/ws",
            maxHeapMb = null,
            gc = null,
        ).copy(
            bazelOutputBase = "/tmp/outbase",
            bazelInstallBase = "/tmp/installbase",
            activeWorkerCount = 2,
            activeSandboxedActionCount = 4,
            subtreeRssMemoryMb = 1800,
            subtreeCpuPercent = 34.5,
        )
        val bazelLog = DaemonLog(
            pid = 30030,
            gradleVersion = "",
            path = Path.of("/tmp/outbase/command.log"),
            tool = "bazel",
            source = "command.log",
        )
        val bazelBuild = Build(
            buildId = "bz-1",
            daemonPid = 30030,
            daemonIdentity = null,
            commandLine = null,
            workingDirectory = "/tmp/ws",
            projectPath = "/tmp/ws",
            startTimeMs = 1_700_000_000_000,
            endTimeMs = 1_700_000_005_000,
            durationSeconds = 5.0,
            peakMemoryMb = 1800,
            avgMemoryMb = 1400,
            peakCpuPercent = 34.5,
            inferredSource = Source.BEP,
            finalStatus = FinalStatus.SUCCESS,
            logSnippet = null,
            tool = io.github.cdsap.daemonitor.domain.model.BuildTool.BAZEL,
            bazelDetails = io.github.cdsap.daemonitor.domain.model.BazelDetailsSummary(bazelVersion = "8.1.1"),
        )
        var state by mutableStateOf(
            LiveUiState(
                processes = listOf(bazel),
                summary = LiveSummary(
                    activeProcessCount = 1,
                    totalRssMb = 1024,
                    highestMemoryPid = 30030,
                    activeProjectCount = 1,
                ),
                detail = DetailState.Selected(bazel),
                daemonLog = bazelLog,
                tailState = LogTailState.Available(listOf("INFO: Build completed successfully")),
                recentBuilds = RecentBuildsState.Loaded(listOf(bazelBuild)),
                isLoading = false,
                isEmpty = false,
            ),
        )
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                Box(Modifier.size(width = 1100.dp, height = 700.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        onNodeWithText("Bazel server / Process detail").assertIsDisplayed()
        onNodeWithTag("process-type-icon-BAZEL_SERVER").assertExists()
        onNodeWithTag("bazel-log-card").assertIsDisplayed()
        onNodeWithText("Bazel log").assertIsDisplayed()
        onNodeWithText("INFO: Build completed successfully").assertExists()
        onNodeWithTag("process-detail-tab-bazel").performClick()
        waitForIdle()
        assertTrue(onAllNodesWithText("Bazel server").fetchSemanticsNodes().size >= 2)
        onNodeWithText("Bazel version").assertExists()
        onNodeWithText("8.1.1").assertExists()
        onNodeWithText("Output base").assertExists()
        onNodeWithText("/tmp/outbase").assertExists()
        onNodeWithText("Active workers").assertExists()
        onNodeWithText("Sandboxed actions").assertExists()
        onNodeWithText("Subtree RSS").assertExists()
        onNodeWithText("1800 MB").assertExists()
        onNodeWithText("Gradle version").assertDoesNotExist()
        onNodeWithText("Gradle daemon log").assertDoesNotExist()

        state = state.copy(
            daemonLog = null,
            tailState = LogTailState.NoLog,
            recentBuilds = RecentBuildsState.Loaded(emptyList()),
        )
        waitForIdle()
        onNodeWithText("No Bazel builds captured yet (neither command.profile.gz nor BEP in reach).").assertExists()
        onNodeWithText("command.profile.gz or BEP is in reach (Daemonitor never enables BEP).", substring = true).assertExists()
    }

    @Test
    fun `process details displays host and capability availability`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess()
        var state by mutableStateOf(LiveUiState(
            processes = listOf(process), detail = DetailState.Selected(process), isLoading = false, isEmpty = false,
            host = ContextState.Loaded(io.github.cdsap.daemonitor.application.HostContext(100, 8, 0.0, 1048576, 2097152,
                scope = "host",
                memoryPressure = io.github.cdsap.daemonitor.domain.model.PlatformMetric("warn", "available", 100, "sysctl"),
                thermalState = io.github.cdsap.daemonitor.domain.model.PlatformMetric("moderate", "available", 100, "notify"),
            )),
            capabilities = ContextState.Loaded(listOf(
                io.github.cdsap.daemonitor.application.MetricCapability("host.cpu.usage_percent", "available"),
                io.github.cdsap.daemonitor.application.MetricCapability("host.cpu.other", "unsupported"),
            )),
        ))
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }
        onNodeWithTag("process-detail-tab-os-io").performClick()
        onNodeWithText("Host context").assertExists()
        onNodeWithText("0.0%").assertExists()
        onNodeWithText("1 / 2 available").assertExists()
        onNodeWithText("Memory pressure").assertExists()
        onNodeWithText("warn").assertExists()
        onNodeWithText("moderate").assertExists()
        onNodeWithText("sysctl").assertExists()
        onNodeWithText("notify").assertExists()
        assertTrue(onAllNodesWithText("stale · 1970-01-01T00:00:00.100Z").fetchSemanticsNodes().size == 3)
        state = state.copy(host = ContextState.Loaded((state.host as ContextState.Loaded).value.copy(
            memoryPressure = io.github.cdsap.daemonitor.domain.model.PlatformMetric("critical", "available", 200, "sysctl"),
            thermalState = io.github.cdsap.daemonitor.domain.model.PlatformMetric(availability = "unsupported", source = "platform"),
        )))
        waitForIdle()
        onNodeWithText("critical").assertExists()
        onNodeWithText("unsupported").assertExists()
        onNodeWithText("warn").assertDoesNotExist()
        onNodeWithText("moderate").assertDoesNotExist()
        onNodeWithText("observation unavailable").assertExists()
    }

    private fun sampleProcess(
        pid: Long = 4321,
        parentPid: Long = 1,
        type: ProcessType = ProcessType.GRADLE_DAEMON,
        commandLine: String = "java org.gradle.launcher.daemon.bootstrap.GradleDaemon 9.5",
        maxHeapMb: Long? = 4096,
        cpuPercent: Double? = 12.0,
        rssMemoryMb: Long = 1024,
        workingDirectory: String? = "/Users/dev/my-app",
        projectPath: String? = workingDirectory,
        gc: String? = "G1",
        status: String = "RUNNING",
        liveHeap: LiveJvmHeap? = null,
    ) = GradleProcess(
        pid = pid,
        parentPid = parentPid,
        type = type,
        commandLine = commandLine,
        workingDirectory = workingDirectory,
        projectPath = projectPath,
        cpuPercent = cpuPercent,
        rssMemoryMb = rssMemoryMb,
        maxHeapMb = maxHeapMb,
        minHeapMb = 256,
        gc = gc,
        youngGcTimeSeconds = 1.234,
        fullGcTimeSeconds = 2.345,
        concurrentGcTimeSeconds = 3.456,
        totalGcTimeSeconds = 7.035,
        javaVersion = "21.0.8",
        javaRuntimeVersion = "21.0.8+9-LTS",
        javaVendor = "Eclipse Adoptium",
        javaVmName = "OpenJDK 64-Bit Server VM",
        javaVmVersion = "21.0.8+9-LTS",
        osName = "Linux",
        osArch = "amd64",
        activeProcessorCount = 8,
        startTimeMs = 1_700_000_000_000,
        status = status,
        automated = false,
        liveHeap = liveHeap,
    )

    @Test
    fun `recent builds section distinguishes states and only appears for Gradle daemons`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val daemon = sampleProcess()
        var state by mutableStateOf(LiveUiState(processes = listOf(daemon), detail = DetailState.Selected(daemon), recentBuilds = RecentBuildsState.Loading, isLoading = false, isEmpty = false))
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }
        onNodeWithTag("process-detail-tab-gradle").performClick()
        onNodeWithText("Loading recent builds…").assertExists()
        state = state.copy(recentBuilds = RecentBuildsState.Loaded(emptyList()))
        onNodeWithText("No recent builds for this daemon.").assertExists()
        val build = Build("b1", daemon.pid, null, null, null, "/project", 1_700_000_000_000, null, 12.5, null, null, null, Source.TERMINAL, FinalStatus.SUCCESS, null, agent = "agent")
        state = state.copy(recentBuilds = RecentBuildsState.Loaded(listOf(build)))
        onNodeWithText("SUCCESS").assertExists()
        onNodeWithText("/project · 12.5 s", substring = true).assertExists()
        onNodeWithText("TERMINAL / agent", substring = true).assertExists()
        state = state.copy(recentBuilds = RecentBuildsState.Unavailable)
        onNodeWithText("Recent builds unavailable.").assertExists()
        val other = sampleProcess(type = ProcessType.KOTLIN_DAEMON)
        state = state.copy(processes = listOf(other), detail = DetailState.Selected(other))
        onNodeWithText("Recent builds").assertDoesNotExist()
    }

    @Test
    fun `first render shows scanning state before the first poll`() = runComposeUiTest {
        mainClock.autoAdvance = false

        setContent { WatcherTheme { LiveMonitorScreen(LiveUiState(), onSelect = {}) } }

        onNodeWithText("Scanning for Gradle and Bazel processes...").assertExists()
    }

    @Test
    fun `poll failure replaces monitoring status with degraded indicator`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val state = LiveUiState(
            isLoading = false,
            pollError = PollError(failedAtMs = 1234, errorType = "IOException"),
        )

        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        onNodeWithText("DEGRADED").assertExists()
        onNodeWithText("MONITORING").assertDoesNotExist()
    }

    @Test
    fun `process table shows the uptime column and the daemon row`() = runComposeUiTest {
        // The screen runs a 1s wall-clock ticker (infinite delay loop); freezing the test clock
        // keeps the composition idle so node queries don't spin.
        mainClock.autoAdvance = false

        val state = LiveUiState(
            processes = listOf(sampleProcess()),
            summary = LiveSummary(activeProcessCount = 1, totalRssMb = 1024, highestMemoryPid = 4321, activeProjectCount = 1),
            isLoading = false,
            isEmpty = false,
        )
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                LiveMonitorScreen(state, onSelect = {})
            }
        }

        onNodeWithText("UPTIME").assertExists()        // new column header
        onNodeWithText("Gradle daemon").assertExists() // classified type label in the row
    }

    @Test
    fun `first-poll cpu shows sampling and wrapper heap explains not probed`() = runComposeUiTest {
        mainClock.autoAdvance = false

        val wrapper = sampleProcess(
            pid = 99,
            type = ProcessType.GRADLE_WRAPPER,
            commandLine = "java org.gradle.wrapper.GradleWrapperMain test",
            cpuPercent = null,
            liveHeap = LiveJvmHeap.unavailable(1_000L),
        ).copy(runtime = io.github.cdsap.daemonitor.domain.model.ProcessRuntime.JVM)
        val idleDaemon = sampleProcess(
            pid = 100,
            cpuPercent = 0.0,
            liveHeap = LiveJvmHeap(
                usedMb = 400,
                committedMb = 512,
                maxMb = 4096,
                sampledAtMs = 1_000L,
                available = true,
            ),
        )
        val state = LiveUiState(
            processes = listOf(wrapper, idleDaemon),
            summary = LiveSummary(activeProcessCount = 2, totalRssMb = 2048, highestMemoryPid = 99, activeProjectCount = 1),
            detail = DetailState.Selected(wrapper),
            isLoading = false,
            isEmpty = false,
        )

        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                LiveMonitorScreen(state, onSelect = {})
            }
        }

        onNodeWithText(LiveMetricLabels.CPU_SAMPLING_COMPACT, useUnmergedTree = true).assertExists()
        onNodeWithText("0%", useUnmergedTree = true).assertExists()
        onNodeWithText(LiveMetricLabels.HEAP_UNAVAILABLE_COMPACT, useUnmergedTree = true).assertExists()
        onNodeWithText("400 MB", useUnmergedTree = true).assertExists()
        onNodeWithText(LiveMetricLabels.cpuDetail(null), useUnmergedTree = true).assertExists()
        onNodeWithText(
            LiveMetricLabels.liveHeapUsedDetail(wrapper.liveHeap, wrapper.type),
            useUnmergedTree = true,
        ).assertExists()
    }

    @Test
    fun `process details show available and missing OS activity independently`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess().copy(
            cpuUserSecondsTotal = 10.25,
            cpuSystemSecondsTotal = null,
            cpuTotalSecondsTotal = 13.0,
            cpuCoresUsed = 0.0,
            logicalProcessorCount = 8,
        )
        val state = LiveUiState(
            processes = listOf(process),
            detail = DetailState.Selected(process),
            isLoading = false,
            isEmpty = false,
        )
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        listOf(
            "CPU user time" to "10.250 s",
            "CPU system time" to "unavailable",
            "CPU total time" to "13.000 s",
            "Cores used" to "0.000",
            "Logical processors" to "8",
        ).forEach { (label, value) ->
            onNodeWithText(label, useUnmergedTree = true).onParent().assert(hasAnyChild(hasText(value)))
        }
    }

    @Test
    fun `missing OS activity is unavailable in ended process details`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess()
        val state = LiveUiState(
            detail = DetailState.Ended(process),
            isLoading = false,
            isEmpty = false,
        )
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        listOf("CPU user time", "CPU system time", "CPU total time", "Cores used", "Logical processors")
            .forEach { label ->
                onNodeWithText(label, useUnmergedTree = true).onParent().assert(hasAnyChild(hasText("unavailable")))
            }
    }

    @Test
    fun `process details shows JVM and operating system metadata`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess()
        val state = LiveUiState(
            processes = listOf(process),
            summary = LiveSummary(activeProcessCount = 1, totalRssMb = 1024, highestMemoryPid = process.pid, activeProjectCount = 1),
            detail = DetailState.Selected(process),
            isLoading = false,
            isEmpty = false,
        )

        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        onNodeWithTag("process-detail-tab-jvm").performClick()
        onNodeWithText("Java runtime").assertExists()
        onNodeWithText("Java VM").assertExists()
        onNodeWithText("Java VM version").assertExists()
        onNodeWithText("OS").assertExists()
        onNodeWithText("OS arch").assertExists()
        onNodeWithText("YGCT").assertExists()
        onNodeWithText("1.234 s").assertExists()
        onNodeWithText("GCT").assertExists()
        onNodeWithText("7.035 s").assertExists()
    }

    @Test
    fun `process details show CPU accounting including zero and unavailable values`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess().copy(
            cpuUserSecondsTotal = 0.0,
            cpuSystemSecondsTotal = 2.75,
            cpuTotalSecondsTotal = 2.75,
            cpuCoresUsed = null,
            resourceScope = "process",
        )
        val state = LiveUiState(processes = listOf(process), detail = DetailState.Selected(process), isLoading = false, isEmpty = false)
        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        onNodeWithText("CPU user time").assertExists()
        onNodeWithText("0.000 s").assertExists()
        onNodeWithText("CPU system time").assertExists()
        onNodeWithText("CPU total time").assertExists()
        onNodeWithText("Cores used").assert(hasAnySibling(hasText("unavailable")))
        onNodeWithText("Resource scope").assertExists()
        onNodeWithText("process").assertExists()
        assertEquals(2, onAllNodesWithText("2.750 s").fetchSemanticsNodes().size)
    }

    @Test
    fun `process details shows current child process snapshot`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val parent = sampleProcess(pid = 100)
        val child = sampleProcess(
            pid = 200,
            parentPid = parent.pid,
            type = ProcessType.GRADLE_WORKER,
            projectPath = "/Users/dev/child-project",
            workingDirectory = "/Users/dev/child-project",
            rssMemoryMb = 256,
            cpuPercent = 7.0,
            liveHeap = LiveJvmHeap(
                usedMb = 64,
                committedMb = 128,
                maxMb = 512,
                sampledAtMs = 2_000,
                available = true,
            ),
        )
        val childWithMissingValues = sampleProcess(
            pid = 201,
            parentPid = parent.pid,
            cpuPercent = null,
            maxHeapMb = null,
            workingDirectory = null,
            projectPath = null,
            gc = null,
            status = "",
        )
        val state = LiveUiState(
            processes = listOf(parent, child, childWithMissingValues),
            summary = LiveSummary(activeProcessCount = 3, totalRssMb = 2304, highestMemoryPid = parent.pid, activeProjectCount = 2),
            detail = DetailState.Selected(parent),
            isLoading = false,
            isEmpty = false,
        )

        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 900.dp, height = 600.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        onNodeWithTag("child-processes").assertExists()
        onNodeWithText("Gradle worker · PID 200").assertExists()
        onNodeWithText("RSS 256 MB · CPU 7% · RUNNING").assertExists()
        onNodeWithText("Project /Users/dev/child-project").assertExists()
        onNodeWithText("Heap 64 MB · GC G1").assertExists()
        onNodeWithText("RSS 1024 MB · CPU … · —").assertExists()
        onNodeWithText("Work dir —").assertExists()
        onNodeWithText("Heap n/a · GC —").assertExists()
    }

    @Test
    fun `leaf process details omit child process pane`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val process = sampleProcess(pid = 100)
        val state = LiveUiState(
            processes = listOf(process),
            summary = LiveSummary(activeProcessCount = 1, totalRssMb = 1024, highestMemoryPid = process.pid, activeProjectCount = 1),
            detail = DetailState.Selected(process),
            isLoading = false,
            isEmpty = false,
        )

        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }

        onNodeWithTag("child-processes").assertDoesNotExist()
        onNodeWithText("CHILD PROCESSES").assertDoesNotExist()
    }

    @Test
    fun `child process pane refreshes with the current snapshot`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val parent = sampleProcess(pid = 100)
        val firstChild = sampleProcess(pid = 200, parentPid = parent.pid, rssMemoryMb = 256)
        val secondChild = sampleProcess(pid = 300, parentPid = parent.pid, rssMemoryMb = 384)
        var state by mutableStateOf(
            LiveUiState(
                processes = listOf(parent, firstChild),
                summary = LiveSummary(activeProcessCount = 2, totalRssMb = 1280, highestMemoryPid = parent.pid, activeProjectCount = 1),
                detail = DetailState.Selected(parent),
                isLoading = false,
                isEmpty = false,
            ),
        )

        setContent { WatcherTheme { LiveMonitorScreen(state, onSelect = {}) } }
        onNodeWithText("Gradle daemon · PID 200").assertExists()

        state = state.copy(
            processes = listOf(parent, secondChild),
            summary = state.summary.copy(totalRssMb = 1408),
            detail = DetailState.Selected(parent),
        )
        waitForIdle()

        onNodeWithText("Gradle daemon · PID 200").assertDoesNotExist()
        onNodeWithText("Gradle daemon · PID 300").assertExists()
        onNodeWithText("RSS 384 MB · CPU 12% · RUNNING").assertExists()
    }

    @Test
    fun `child process pane remains usable in a narrow layout`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val parent = sampleProcess(pid = 100)
        val child = sampleProcess(pid = 200, parentPid = parent.pid, rssMemoryMb = 256)
        val state = LiveUiState(
            processes = listOf(parent, child),
            summary = LiveSummary(activeProcessCount = 2, totalRssMb = 1280, highestMemoryPid = parent.pid, activeProjectCount = 1),
            detail = DetailState.Selected(parent),
            isLoading = false,
            isEmpty = false,
        )

        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 500.dp, height = 600.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        onNodeWithTag("child-processes").assertExists()
        onNodeWithText("Gradle daemon · PID 200").assertExists()
    }

    @Test
    fun `live monitor keeps memory graph out of the process table tab`() = runComposeUiTest {
        mainClock.autoAdvance = false

        val state = LiveUiState(
            processes = listOf(sampleProcess()),
            summary = LiveSummary(activeProcessCount = 1, totalRssMb = 1024, highestMemoryPid = 4321, activeProjectCount = 1),
            isLoading = false,
            isEmpty = false,
        )
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                LiveMonitorScreen(state, onSelect = {})
            }
        }

        onNodeWithText("Memory allocation").assertDoesNotExist()
        onNodeWithText("UPTIME").assertExists()
        onNodeWithText("Process monitor").assertExists()
        onNodeWithText("Gradle daemon").assertExists()
    }

    @Test
    fun `overflowing process detail content can be scrolled to the end`() = runComposeUiTest {
        mainClock.autoAdvance = false

        val longCommandLine = buildString {
            append("java org.gradle.launcher.daemon.bootstrap.GradleDaemon")
            repeat(120) { index -> append(" -Ddaemonitor.test.$index=value$index") }
        }
        val process = sampleProcess(commandLine = longCommandLine)
        val state = LiveUiState(
            processes = listOf(process),
            summary = LiveSummary(activeProcessCount = 1, totalRssMb = 1024, highestMemoryPid = 4321, activeProjectCount = 1),
            detail = DetailState.Selected(process),
            isLoading = false,
            isEmpty = false,
        )

        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                Box(Modifier.size(width = 900.dp, height = 600.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        val hasScrollableDetailContent = SemanticsMatcher("has overflowing vertical scroll range") { node ->
            val range = node.config.getOrNull(SemanticsProperties.VerticalScrollAxisRange)
            range != null && range.maxValue() > 0f
        }
        val hasScrolledDetailContent = SemanticsMatcher("has advanced vertical scroll range") { node ->
            val range = node.config.getOrNull(SemanticsProperties.VerticalScrollAxisRange)
            range != null && range.value() > 0f
        }

        onNodeWithTag("process-detail-tab-process").performClick()
        val detailPane = onNodeWithTag("process-detail-scroll")
        detailPane.assert(hasScrollableDetailContent)
        detailPane.performTouchInput { swipeUp() }
        detailPane.assert(hasScrolledDetailContent)
        onNodeWithText("UPTIME").assertIsDisplayed()
        onNodeWithText("Gradle daemon log").assertIsDisplayed()
    }

    @Test
    fun `arrow keys cycle the selected process`() = runComposeUiTest {
        mainClock.autoAdvance = false

        val processes = listOf(
            sampleProcess(pid = 100, type = ProcessType.GRADLE_DAEMON),
            sampleProcess(pid = 200, type = ProcessType.GRADLE_WRAPPER),
            sampleProcess(pid = 300, type = ProcessType.KOTLIN_DAEMON),
        )
        val state = LiveUiState(
            processes = processes,
            summary = LiveSummary(activeProcessCount = 3, totalRssMb = 3072, highestMemoryPid = 100, activeProjectCount = 1),
            isLoading = false,
            isEmpty = false,
        )
        var selectedPid by mutableStateOf<Long?>(null)

        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                LiveMonitorScreen(
                    state = state.copy(
                        detail = selectedPid?.let { pid ->
                            DetailState.Selected(processes.first { it.pid == pid })
                        } ?: DetailState.NoSelection,
                    ),
                    onSelect = { selectedPid = it },
                )
            }
        }

        val list = onNodeWithTag("live-process-list")
        list.requestFocus()
        waitForIdle()
        list.performKeyInput {
            keyDown(Key.DirectionDown)
            keyUp(Key.DirectionDown)
        }
        waitForIdle()
        assertEquals(100L, selectedPid)

        list.performKeyInput {
            keyDown(Key.DirectionDown)
            keyUp(Key.DirectionDown)
        }
        waitForIdle()
        assertEquals(200L, selectedPid)

        list.performKeyInput {
            keyDown(Key.DirectionUp)
            keyUp(Key.DirectionUp)
        }
        waitForIdle()
        assertEquals(100L, selectedPid)

        list.performKeyInput {
            keyDown(Key.DirectionUp)
            keyUp(Key.DirectionUp)
        }
        waitForIdle()
        assertEquals(300L, selectedPid) // wraps
    }

    @Test
    fun `process table shows PID so peak memory PID can be matched without opening detail`() = runComposeUiTest {
        mainClock.autoAdvance = false

        val peak = sampleProcess(pid = 6227, type = ProcessType.GRADLE_DAEMON)
        val other = sampleProcess(pid = 1001, type = ProcessType.KOTLIN_DAEMON, rssMemoryMb = 512)
        val state = LiveUiState(
            processes = listOf(peak, other),
            summary = LiveSummary(
                activeProcessCount = 2,
                totalRssMb = 1536,
                highestMemoryPid = 6227,
                activeProjectCount = 1,
            ),
            isLoading = false,
            isEmpty = false,
        )
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                LiveMonitorScreen(state, onSelect = {})
            }
        }

        assertTrue(onAllNodesWithText("PID").fetchSemanticsNodes().isNotEmpty())
        // Peak tile and the matching table cell both show the PID.
        assertTrue(onAllNodesWithText("6227").fetchSemanticsNodes().size >= 2)
        onNodeWithText("PEAK MEMORY PID").assertExists()
        onNodeWithTag("peak-memory-pid-tile").assertExists()
    }

    @Test
    fun `clicking peak memory PID tile selects that process`() = runComposeUiTest {
        mainClock.autoAdvance = false

        val peak = sampleProcess(pid = 6227, type = ProcessType.GRADLE_DAEMON)
        val other = sampleProcess(pid = 1001, type = ProcessType.KOTLIN_DAEMON, rssMemoryMb = 512)
        val processes = listOf(peak, other)
        val state = LiveUiState(
            processes = processes,
            summary = LiveSummary(
                activeProcessCount = 2,
                totalRssMb = 1536,
                highestMemoryPid = 6227,
                activeProjectCount = 1,
            ),
            isLoading = false,
            isEmpty = false,
        )
        var selectedPid by mutableStateOf<Long?>(null)

        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                LiveMonitorScreen(
                    state = state.copy(
                        detail = selectedPid?.let { pid ->
                            DetailState.Selected(processes.first { it.pid == pid })
                        } ?: DetailState.NoSelection,
                    ),
                    onSelect = { selectedPid = it },
                )
            }
        }

        assertNull(selectedPid)
        onNodeWithTag("peak-memory-pid-tile").assertExists().performClick()
        waitForIdle()
        assertEquals(6227L, selectedPid)
        onNodeWithText("PID 6227 · Gradle daemon", substring = true).assertExists()
    }

    @Test
    fun `grouped mode shows daemon aggregate and nested child rows`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val daemon = sampleProcess(pid = 100, rssMemoryMb = 1_000)
        val worker = sampleProcess(
            pid = 200,
            parentPid = daemon.pid,
            type = ProcessType.GRADLE_WORKER,
            rssMemoryMb = 250,
        )
        val state = LiveUiState(
            processes = listOf(daemon, worker),
            summary = LiveSummary(activeProcessCount = 2, totalRssMb = 1_250, highestMemoryPid = daemon.pid, activeProjectCount = 1),
            isLoading = false,
            isEmpty = false,
        )

        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 900.dp, height = 600.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        onNodeWithText("Grouped").performClick()
        waitForIdle()

        onNodeWithText("▾", useUnmergedTree = true).assertExists()
        onNodeWithText("Gradle worker", useUnmergedTree = true).assertExists()
        assertTrue(onAllNodesWithText("PID").fetchSemanticsNodes().isNotEmpty())
    }

    @Test
    fun `live table uses compact columns at default 1180x760 and shows GC breakdown when wide`() {
        val daemon = sampleProcess(pid = 50527, rssMemoryMb = 1_227)
        val bazel = sampleProcess(pid = 50577, type = ProcessType.BAZEL_SERVER, projectPath = "/tmp/bazel-app", rssMemoryMb = 315)
        val state = LiveUiState(
            processes = listOf(daemon, bazel),
            detail = DetailState.Selected(bazel),
            isLoading = false,
            isEmpty = false,
        )

        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent {
                WatcherTheme {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
            // Compact table at 1180dp keeps GCT (s) while reserving room for full PID/RSS/Type.
            assertTrue(onAllNodesWithText("GCT (S)").fetchSemanticsNodes().isNotEmpty())
            onNodeWithText("YGCT (S)").assertDoesNotExist()
            val pidBounds = onNodeWithText("50527").fetchSemanticsNode().boundsInRoot
            assertTrue(pidBounds.width >= 40f, "PID column too narrow at 1180dp: $pidBounds")
            // Bazel detail tabs, including diagnostics, exist and fit in the compact tab bar.
            listOf("overview", "diagnostics", "jvm", "os-io", "process", "bazel").forEach { tag ->
                onNodeWithTag("process-detail-tab-$tag").assertIsDisplayed()
            }
        }

        runSkikoComposeUiTest(Size(1600f, 860f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent {
                WatcherTheme {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
            assertTrue(onAllNodesWithText("YGCT (S)").fetchSemanticsNodes().isNotEmpty())
            assertTrue(onAllNodesWithText("FGCT (S)").fetchSemanticsNodes().isNotEmpty())
            assertTrue(onAllNodesWithText("CGCT (S)").fetchSemanticsNodes().isNotEmpty())
            assertTrue(onAllNodesWithText("GCT (S)").fetchSemanticsNodes().isNotEmpty())
        }
    }

    @Test
    fun `multi-build-system sections render independently and collapse while preserving totals`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val gradle = sampleProcess(pid = 10, type = ProcessType.GRADLE_DAEMON, rssMemoryMb = 900)
        val bazelKotlin = sampleProcess(pid = 20, type = ProcessType.BAZEL_WORKER, rssMemoryMb = 500)
            .copy(
                buildSystem = io.github.cdsap.daemonitor.domain.model.BuildSystem.BAZEL,
                runtime = io.github.cdsap.daemonitor.domain.model.ProcessRuntime.JVM,
                toolchain = io.github.cdsap.daemonitor.domain.model.Toolchain.KOTLIN,
            )
        val bazelSwift = sampleProcess(pid = 21, type = ProcessType.BAZEL_WORKER, rssMemoryMb = 300)
            .copy(
                buildSystem = io.github.cdsap.daemonitor.domain.model.BuildSystem.BAZEL,
                runtime = io.github.cdsap.daemonitor.domain.model.ProcessRuntime.NATIVE,
                toolchain = io.github.cdsap.daemonitor.domain.model.Toolchain.SWIFT,
            )
        val xcode = sampleProcess(pid = 30, type = ProcessType.XCODE_BUILD_SERVICE, rssMemoryMb = 420)
        val amper = sampleProcess(pid = 40, type = ProcessType.KOTLIN_TOOLCHAIN, rssMemoryMb = 350)
        val state = LiveUiState(
            processes = listOf(gradle, bazelKotlin, bazelSwift, xcode, amper),
            isLoading = false,
            isEmpty = false,
        )

        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 1280.dp, height = 900.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        onNodeWithTag("build-system-section-gradle").assertExists()
        onNodeWithTag("build-system-section-bazel").assertExists()
        onNodeWithTag("build-system-section-xcode").assertExists()
        onNodeWithTag("build-system-section-amper").assertExists()
        onNodeWithText("Kotlin Toolchain (1)", substring = true).assertExists()
        onNodeWithText("Bazel Kotlin worker", useUnmergedTree = true).assertExists()
        onNodeWithText("Bazel Swift worker", useUnmergedTree = true).assertExists()

        // Collapse Bazel section: rows hide, but header total (800 MB RSS) remains unchanged.
        onNodeWithTag("build-system-section-bazel").performClick()
        waitForIdle()
        onNodeWithText("Bazel Kotlin worker", useUnmergedTree = true).assertDoesNotExist()
        onNodeWithText("Bazel (2)", substring = true).assertExists()
        onNodeWithText("800 MB RSS", substring = true).assertExists()
    }

    @Test
    fun `gradle daemon log card stacks metadata and body without vertical overlap`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val daemon = sampleProcess(pid = 50527)
        val logPath = Path.of("/Users/dev/.gradle/daemon/9.6.1/daemon-50527.out.log")
        var state by mutableStateOf(
            LiveUiState(
                processes = listOf(daemon),
                detail = DetailState.NoSelection,
                tailState = LogTailState.NoSelection,
                isLoading = false,
                isEmpty = false,
            ),
        )
        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 1180.dp, height = 760.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }

        val cardBounds = onNodeWithTag("gradle-log-card").fetchSemanticsNode().boundsInRoot
        val noSelVersion = onNodeWithText("Gradle version").fetchSemanticsNode().boundsInRoot
        val noSelPath = onNodeWithText("Log path").fetchSemanticsNode().boundsInRoot
        val noSelHint = onNodeWithText("Select a Gradle daemon to see its daemon log.", substring = true).fetchSemanticsNode().boundsInRoot
        assertTrue(noSelVersion.bottom <= noSelPath.top, "Gradle version ($noSelVersion) overlapped Log path ($noSelPath)")
        assertTrue(noSelPath.bottom <= noSelHint.top, "Log path ($noSelPath) overlapped empty state ($noSelHint)")
        assertTrue(noSelHint.bottom <= cardBounds.bottom, "Empty state hint ($noSelHint) clipped outside log card ($cardBounds)")
        onNodeWithText("ATTRIBUTED PROJECTS").assertExists()

        state = state.copy(
            detail = DetailState.Selected(daemon),
            daemonLog = DaemonLog(daemon.pid, "9.6.1", logPath),
            tailState = LogTailState.Available(listOf("2026-11-25 [DEBUG] [org.gradle.Daemon] ready")),
        )
        waitForIdle()

        val selVersion = onNodeWithText("Gradle version").fetchSemanticsNode().boundsInRoot
        val selPath = onNodeWithText("Log path").fetchSemanticsNode().boundsInRoot
        val selLine = onNodeWithText("2026-11-25 [DEBUG] [org.gradle.Daemon] ready").fetchSemanticsNode().boundsInRoot
        assertTrue(selVersion.bottom <= selPath.top, "Selected Gradle version ($selVersion) overlapped Log path ($selPath)")
        assertTrue(selPath.bottom <= selLine.top, "Selected Log path ($selPath) overlapped log tail ($selLine)")
    }

    @Test
    fun `project column falls back to working directory when project path is null`() = runComposeUiTest {
        mainClock.autoAdvance = false
        val withProject = sampleProcess(pid = 101, projectPath = "/work/checkout-service", workingDirectory = "/work/other")
        val withWorkDirOnly = sampleProcess(pid = 102, projectPath = null, workingDirectory = "/private/tmp/gradle-app/")
        val withWindowsWorkDir = sampleProcess(pid = 103, type = ProcessType.TEST_WORKER, projectPath = null, workingDirectory = "C:\\repo\\app\\")
        val withNeither = sampleProcess(pid = 104, projectPath = null, workingDirectory = null)

        assertEquals("checkout-service", displayProjectLabel(withProject))
        assertEquals("gradle-app", displayProjectLabel(withWorkDirOnly))
        assertEquals("app", displayProjectLabel(withWindowsWorkDir))
        assertNull(displayProjectLabel(withNeither))

        val state = LiveUiState(
            processes = listOf(withProject, withWorkDirOnly, withWindowsWorkDir, withNeither),
            isLoading = false,
            isEmpty = false,
        )
        setContent {
            WatcherTheme {
                Box(Modifier.size(width = 1180.dp, height = 760.dp)) {
                    LiveMonitorScreen(state, onSelect = {})
                }
            }
        }
        onNodeWithText("checkout-service").assertExists()
        onNodeWithText("gradle-app").assertExists()
        onNodeWithText("app").assertExists()
    }

    @Test
    fun `diagnostics tab shows an empty rule list as not healthy and a detected rule with its limitation`() {
        val process = sampleProcess(pid = 7)
        val empty = LiveUiState(
            processes = listOf(process),
            detail = DetailState.Selected(process),
            diagnostics = ContextState.Loaded(emptyList()),
            isLoading = false,
            isEmpty = false,
        )
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent { WatcherTheme { LiveMonitorScreen(empty, onSelect = {}) } }
            onNodeWithTag("process-detail-tab-diagnostics").performClick()
            onNodeWithText("No rules ran. This is not a healthy verdict.").assertIsDisplayed()
        }
        val detected = empty.copy(
            diagnostics = ContextState.Loaded(listOf(ProcessDiagnostic(
                ruleId = "rss_growth",
                assessment = "DETECTED",
                severity = "WARNING",
                explanation = "rss grew",
                limitations = listOf("missed_short_lived_processes"),
            ))),
        )
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent { WatcherTheme { LiveMonitorScreen(detected, onSelect = {}) } }
            onNodeWithTag("process-detail-tab-diagnostics").performClick()
            onNodeWithText("rss_growth").assertIsDisplayed()
            onNodeWithText("DETECTED").assertIsDisplayed()
            onNodeWithText("WARNING").assertIsDisplayed()
            onNodeWithText("rss grew").assertIsDisplayed()
            onNodeWithText("missed_short_lived_processes").assertIsDisplayed()
        }
    }

    @Test
    fun `overview draws separate incarnation lanes and does not invent an exit time`() {
        val process = sampleProcess(pid = 7)
        val lanes = LiveUiState(
            processes = listOf(process),
            detail = DetailState.Selected(process),
            lifecycle = ContextState.Loaded(LifecycleSnapshot(
                hostId = "host-a",
                sinceMs = 1,
                untilMs = 500,
                limitations = listOf("unobserved_processes_are_omitted"),
                lanes = listOf(
                    LifecycleLane(
                        processInstanceId = "host-a:7:100",
                        hostId = "host-a",
                        pid = 7,
                        createTimeMs = 100,
                        firstObservedMs = 140,
                        lastObservedMs = 180,
                        state = "disappeared",
                        disappearanceDetectedAtMs = 200,
                        association = "ambiguous",
                        sessions = listOf("s1", "s2"),
                        gaps = listOf(LifecycleGap(150, 160)),
                        limitations = listOf("disappearance_is_not_exit_time"),
                    ),
                    LifecycleLane(
                        processInstanceId = "host-a:7:300",
                        hostId = "host-a",
                        pid = 7,
                        createTimeMs = 300,
                        firstObservedMs = 300,
                        lastObservedMs = 400,
                        state = "active",
                        disappearanceDetectedAtMs = null,
                        association = "confirmed",
                        sessions = emptyList(),
                        gaps = emptyList(),
                        limitations = emptyList(),
                    ),
                ),
            )),
            isLoading = false,
            isEmpty = false,
        )
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent { WatcherTheme { LiveMonitorScreen(lanes, onSelect = {}) } }
            onNodeWithTag("incarnation-lane-host-a:7:100").assertExists()
            onNodeWithTag("incarnation-lane-host-a:7:300").assertExists()
            onNodeWithText("200 (missed poll, not an exit)").assertIsDisplayed()
            onNodeWithText("ambiguous").assertIsDisplayed()
            onNodeWithText("150..160").assertIsDisplayed()
            onNodeWithText("disappearance_is_not_exit_time").assertIsDisplayed()
            onNodeWithText("exited").assertDoesNotExist()
        }
        val empty = lanes.copy(lifecycle = ContextState.Loaded(LifecycleSnapshot("host-a", 1, 500, emptyList(), emptyList())))
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent { WatcherTheme { LiveMonitorScreen(empty, onSelect = {}) } }
            onNodeWithText("No observed incarnation in this window. Unobserved processes are omitted.").assertIsDisplayed()
        }
    }

    @Test
    fun `overview prints core clock timestamps that are far from the client`() {
        val create = 4_102_444_800_000L
        val first = 4_102_444_805_000L
        val last = 4_102_444_810_000L
        val gone = 4_102_444_815_000L
        val process = sampleProcess(pid = 7)
        val lanes = LiveUiState(
            processes = listOf(process),
            detail = DetailState.Selected(process),
            lifecycle = ContextState.Loaded(LifecycleSnapshot(
                hostId = "host-a",
                sinceMs = create,
                untilMs = gone,
                limitations = emptyList(),
                lanes = listOf(
                    LifecycleLane(
                        processInstanceId = "host-a:7:$create",
                        hostId = "host-a",
                        pid = 7,
                        createTimeMs = create,
                        firstObservedMs = first,
                        lastObservedMs = last,
                        state = "disappeared",
                        disappearanceDetectedAtMs = gone,
                        association = "none",
                        sessions = emptyList(),
                        gaps = emptyList(),
                        limitations = emptyList(),
                    ),
                ),
            )),
            isLoading = false,
            isEmpty = false,
        )
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            mainClock.autoAdvance = false
            setContent { WatcherTheme { LiveMonitorScreen(lanes, onSelect = {}) } }
            onNodeWithText(create.toString()).assertExists()
            onNodeWithText(first.toString()).assertExists()
            onNodeWithText(last.toString()).assertExists()
            onNodeWithText("$gone (missed poll, not an exit)").assertExists()
            onNodeWithText("unknown").assertExists()
            onNodeWithText("exited").assertDoesNotExist()
        }
    }
}
