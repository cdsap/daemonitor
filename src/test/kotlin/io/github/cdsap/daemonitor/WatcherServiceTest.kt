package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.DaemonBuildSource
import io.github.cdsap.daemonitor.application.DefaultDaemonitorQueryService
import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.DaemonLogLine
import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.application.DaemonLogTailResult
import io.github.cdsap.daemonitor.application.PollMonitoring
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.platform.ProcessExiter
import io.github.cdsap.daemonitor.application.platform.UrlOpener
import io.github.cdsap.daemonitor.application.update.ApplyUpdate
import io.github.cdsap.daemonitor.application.update.CheckForUpdate
import io.github.cdsap.daemonitor.application.update.PrepareUpdate
import io.github.cdsap.daemonitor.application.update.UpdateService
import io.github.cdsap.daemonitor.application.update.UpdateSource
import io.github.cdsap.daemonitor.collect.DaemonLogWatcher
import io.github.cdsap.daemonitor.collect.ProcessCollector
import io.github.cdsap.daemonitor.config.MonitoringConfig
import io.github.cdsap.daemonitor.domain.BuildAggregator
import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Source
import io.github.cdsap.daemonitor.mcp.DaemonitorMcpServer
import io.github.cdsap.daemonitor.remote.FrameExchange
import io.github.cdsap.daemonitor.remote.HostPhase
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.SshFrames
import io.github.cdsap.daemonitor.remote.quietPauseProcess
import io.github.cdsap.daemonitor.remote.stderrExitProcess
import io.github.cdsap.daemonitor.ui.live.hostStatus
import io.github.cdsap.daemonitor.store.SettingsStore
import io.github.cdsap.daemonitor.store.WatcherDatabase
import io.github.cdsap.daemonitor.ui.live.ContextState
import io.github.cdsap.daemonitor.ui.live.DetailState
import io.github.cdsap.daemonitor.ui.live.LogTailState
import io.github.cdsap.daemonitor.ui.live.RecentBuildsState
import io.github.cdsap.daemonitor.ui.live.VisualTimeRange
import io.github.cdsap.daemonitor.ui.settings.UpdateUiState
import io.github.cdsap.daemonitor.update.UpdateApplier
import io.github.cdsap.daemonitor.update.UpdateCheckResult
import io.github.cdsap.daemonitor.update.UpdateInstaller
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import org.junit.jupiter.api.io.TempDir
import java.nio.file.Path
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class WatcherServiceTest {
    @Test
    fun `invalidated connection rejects a completed poll and clears peer selection`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.inMemory()
        val peer = object : io.github.cdsap.daemonitor.application.HostContextSource,
            io.github.cdsap.daemonitor.application.ObservationConnection {
            override val connectionId = "connection-one"
            override var isCurrent = true
            override fun host() = io.github.cdsap.daemonitor.application.HostContext(null, null, null, null, null)
            override fun capabilities() = emptyList<io.github.cdsap.daemonitor.application.MetricCapability>()
        }
        val runtime = WatcherRuntime(
            processSource = ProcessSource { emptyList() },
            logSource = object : DaemonLogSource {
                override fun discover() = emptyList<DaemonLog>()
                override fun readNewLines(log: DaemonLog) = emptyList<DaemonLogLine>()
                override fun tailFor(log: DaemonLog) = emptyList<String>()
            },
            aggregator = BuildAggregator(), builds = database, samples = database,
        )
        val process = sampleProcess(pid = 42, rssMb = 100)
        val service = WatcherService.forTests(
            runtime = runtime, buildRepository = database, retentionRepository = database,
            settingsRepository = SettingsStore(tmp.resolve("settings.properties")),
            hostContextSource = peer,
            pollAction = {
                peer.isCurrent = false
                PollMonitoring.PollResult(listOf(process), emptyList(), buildsChanged = false)
            },
            mcpServerFactory = { DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() })) },
            uiDispatcher = UnconfinedTestDispatcher(testScheduler),
        )
        try {
            service.liveViewModel.onPoll(listOf(process))
            service.liveViewModel.select(process.pid, true)
            service.pollSafely()
            assertTrue(service.liveViewModel.state.value.processes.isEmpty())
            assertEquals(io.github.cdsap.daemonitor.ui.live.DetailState.NoSelection, service.liveViewModel.state.value.detail)
            assertTrue(service.liveViewModel.state.value.rssTimeline.isEmpty())
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `visual range loads retained samples from the requested window`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        database.save(sampleProcess(pid = 10, rssMb = 100), 2_600_000)
        database.save(sampleProcess(pid = 10, rssMb = 200), 2_800_000)
        val service = service(database, tmp, uiDispatcher = uiDispatcher, clock = { 3_600_000 }) {
            PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false)
        }
        try {
            service.start(backgroundScope)
            service.setVisualTimeRange(VisualTimeRange.FIFTEEN_MINUTES)
            advanceUntilIdle()

            val state = service.visualTimelineViewModel.state.value
            assertEquals(VisualTimeRange.FIFTEEN_MINUTES, state.range)
            assertEquals(listOf(2_800_000L), state.samples.map { it.atMs })
            assertEquals(200L, state.samples.single().totalRssMb)
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `failed poll records sanitized error and failure timestamp`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        val service = service(database, tmp, uiDispatcher = uiDispatcher, clock = { 100 }) {
            error("secret command line and log content")
        }
        try {
            service.pollSafely()

            val error = service.liveViewModel.state.value.pollError
            assertEquals(100, error?.failedAtMs)
            assertEquals("IllegalStateException", error?.errorType)
            assertFalse(error.toString().contains("secret"))
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `repeated failure replaces the latest failure timestamp`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        var now = 100L
        var firstFailure = true
        val service = service(database, tmp, uiDispatcher = uiDispatcher, clock = { now }) {
            if (firstFailure) throw IllegalArgumentException("first failure")
            error("second failure")
        }
        try {
            service.pollSafely()
            firstFailure = false
            now = 200
            service.pollSafely()

            val error = service.liveViewModel.state.value.pollError
            assertEquals(200, error?.failedAtMs)
            assertEquals("IllegalStateException", error?.errorType)
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `successful retry clears the previous failure`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        var fail = true
        val service = service(database, tmp, uiDispatcher = uiDispatcher) {
            if (fail) error("failure")
            PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false)
        }
        try {
            service.pollSafely()
            fail = false
            service.pollSafely()

            assertNull(service.liveViewModel.state.value.pollError)
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `select loads daemon log immediately without waiting for another poll`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        val process = GradleProcess(
            pid = 42,
            parentPid = 1,
            type = ProcessType.GRADLE_DAEMON,
            commandLine = "java GradleDaemon",
            workingDirectory = "/project",
            projectPath = "/project",
            cpuPercent = 1.0,
            rssMemoryMb = 512,
            maxHeapMb = 1024,
            minHeapMb = null,
            gc = "G1",
            startTimeMs = 1,
            status = "RUNNING",
        )
        val log = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        var expectedLog = log
        var tailLines = listOf("immediate-tail")
        var tailCalls = 0
        val logSource = object : DaemonLogSource {
            override fun discover(): List<DaemonLog> = listOf(log)
            override fun readNewLines(log: DaemonLog): List<DaemonLogLine> = emptyList()
            override fun tailFor(log: DaemonLog): List<String> {
                assertEquals(expectedLog, log)
                tailCalls += 1
                return tailLines
            }
        }
        val runtime = WatcherRuntime(
            processSource = ProcessSource { listOf(process) },
            logSource = logSource,
            aggregator = BuildAggregator(
                sampleProvider = database::samplesInWindow,
                ambientEnvNames = emptySet(),
                logSnippetLimit = with(MonitoringConfig.DEFAULT.logSnippetLimit) {
                    BuildAggregator.LogSnippetLimit(lines = lines, chars = chars)
                },
            ),
            builds = database,
            samples = database,
        )
        val buildQueries = mutableListOf<Triple<Long, Long, Int>>()
        val service = WatcherService.forTests(
            runtime = runtime,
            buildRepository = database,
            retentionRepository = database,
            settingsRepository = SettingsStore(tmp.resolve("settings.properties")),
            pollAction = { runtime.pollOnce() },
            mcpServerFactory = {
                DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() }))
            },
            uiDispatcher = uiDispatcher,
            ioDispatcher = StandardTestDispatcher(testScheduler),
            daemonBuildSource = { pid, start, limit -> buildQueries += Triple(pid, start, limit); emptyList() },
        )
        try {
            service.start(backgroundScope)
            runCurrent()
            assertEquals(listOf(42L), service.liveViewModel.state.value.processes.map { it.pid })
            assertEquals(LogTailState.NoSelection, service.liveViewModel.state.value.tailState)
            val tailCallsAfterPoll = tailCalls

            service.select(42)
            runCurrent()

            assertTrue(tailCalls > tailCallsAfterPoll)
            assertEquals(LogTailState.Available(listOf("immediate-tail")), service.liveViewModel.state.value.tailState)
            assertEquals(log, service.liveViewModel.state.value.daemonLog)
            assertEquals(listOf(Triple(42L, 1L, 20)), buildQueries)
            assertEquals(RecentBuildsState.Loaded(emptyList()), service.liveViewModel.state.value.recentBuilds)
            // Selection must use the published metadata snapshot, including an empty readable log.
            expectedLog = log.copy(path = tmp.resolve("daemon-42.out.log"))
            tailLines = emptyList()
            service.liveViewModel.onPoll(listOf(process), daemonLogs = listOf(expectedLog))
            service.select(42)
            runCurrent()
            assertEquals(expectedLog, service.liveViewModel.state.value.daemonLog)
            assertEquals(LogTailState.Available(emptyList()), service.liveViewModel.state.value.tailState)
            assertEquals(2, buildQueries.size)
            // A poll can discover the log while an earlier selection read is still queued.
            service.liveViewModel.onPoll(listOf(process))
            service.select(42)
            service.liveViewModel.onPoll(
                listOf(process),
                DaemonLogTailResult.Lines(listOf("fresh poll tail")),
                listOf(expectedLog),
            )
            runCurrent()
            assertEquals(LogTailState.Available(listOf("fresh poll tail")), service.liveViewModel.state.value.tailState)
            val other = process.copy(pid = 43, type = ProcessType.KOTLIN_DAEMON)
            service.liveViewModel.onPoll(listOf(other))
            service.select(43)
            runCurrent()
            assertEquals(3, buildQueries.size)
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `buildsChanged refreshes History and selected Live recent builds`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        val process = sampleProcess(pid = 42, rssMb = 512)
        // HistoryViewModel filters by wall-clock time range; keep the fixture inside the default window.
        val finished = retainedBuild(
            buildId = "live-finish",
            pid = 42,
            startMs = System.currentTimeMillis() - 1_000,
        )
        var daemonQueries = 0
        var pendingFinishedBuild = false
        val service = WatcherService.forTests(
            runtime = WatcherRuntime(
                processSource = ProcessSource { listOf(process) },
                logSource = DaemonLogWatcher(),
                aggregator = BuildAggregator(
                    sampleProvider = database::samplesInWindow,
                    ambientEnvNames = emptySet(),
                    logSnippetLimit = with(MonitoringConfig.DEFAULT.logSnippetLimit) {
                        BuildAggregator.LogSnippetLimit(lines = lines, chars = chars)
                    },
                ),
                builds = database,
                samples = database,
            ),
            buildRepository = database,
            retentionRepository = database,
            settingsRepository = SettingsStore(tmp.resolve("settings.properties")),
            pollAction = {
                val changed = pendingFinishedBuild
                if (pendingFinishedBuild) {
                    database.save(finished)
                    pendingFinishedBuild = false
                }
                PollMonitoring.PollResult(
                    processes = listOf(process),
                    daemonLogs = emptyList(),
                    buildsChanged = changed,
                )
            },
            mcpServerFactory = {
                DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() }))
            },
            uiDispatcher = uiDispatcher,
            ioDispatcher = uiDispatcher,
            daemonBuildSource = { _, _, _ ->
                daemonQueries += 1
                database.findByDaemon(42, 20)
            },
        )
        try {
            service.start(backgroundScope)
            advanceUntilIdle()
            service.select(42)
            advanceUntilIdle()
            assertEquals(1, daemonQueries)
            assertEquals(RecentBuildsState.Loaded(emptyList()), service.liveViewModel.state.value.recentBuilds)
            assertTrue(service.historyViewModel.state.value.builds.none { it.buildId == "live-finish" })

            pendingFinishedBuild = true
            service.pollOnce()
            advanceUntilIdle()

            assertEquals(listOf("live-finish"), service.historyViewModel.state.value.builds.map { it.buildId })
            assertTrue(daemonQueries >= 2)
            val recent = service.liveViewModel.state.value.recentBuilds
            assertTrue(recent is RecentBuildsState.Loaded)
            assertEquals(listOf("live-finish"), recent.builds.map { it.buildId })
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `starting service checks for updates`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        var updateChecks = 0
        val service = service(
            database = database,
            tmp = tmp,
            uiDispatcher = uiDispatcher,
            updateService = UpdateService(
                checkForUpdate = CheckForUpdate(
                    source = UpdateSource {
                        updateChecks += 1
                        UpdateCheckResult.UpToDate("1.0.3")
                    },
                    currentVersion = { "1.0.3" },
                ),
                prepareUpdate = PrepareUpdate(UpdateInstaller { _, _ -> null }),
                applyUpdate = ApplyUpdate(UpdateApplier {}, ProcessExiter {}),
                urlOpener = UrlOpener {},
            ),
        ) {
            PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false)
        }
        try {
            service.start(backgroundScope)
            advanceUntilIdle()

            assertEquals(1, updateChecks)
            assertEquals(UpdateUiState.UpToDate("1.0.3"), service.settingsViewModel.state.value.updateState)
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `stop joins background work before database close`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.open(tmp.resolve("watcher.db"))
        val uiDispatcher = UnconfinedTestDispatcher(testScheduler)
        val pollEntered = CompletableDeferred<Unit>()
        val releasePoll = CompletableDeferred<Unit>()
        var pollStillRunningAfterStop = false
        val service = service(database, tmp, uiDispatcher = uiDispatcher) {
            pollEntered.complete(Unit)
            releasePoll.await()
            pollStillRunningAfterStop = true
            PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false)
        }
        try {
            service.start(backgroundScope)
            withTimeout(5_000) { pollEntered.await() }

            withTimeout(5_000) { service.stop() }
            // Closing must be safe only after stop has joined in-flight IO.
            database.close()

            assertFalse(pollStillRunningAfterStop)
        } finally {
            releasePoll.cancel()
            runCatching { service.stop() }
            runCatching { database.close() }
        }
    }

    @Test
    fun `remote selection shows the bridge lifecycle lane and not the desktop clock`(@TempDir tmp: Path) = runTest {
        val frames = RoutingFrames(
            processes = """{"processes":[{"pid":7,"type":"GRADLE_DAEMON","start_time_ms":4102444800000,"command_line":"gradle","rss_memory_mb":1},{"pid":8,"type":"BAZEL_SERVER","start_time_ms":4102444800000,"command_line":"bazel","rss_memory_mb":1}]}""",
            health = """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}""",
            lifecycle = """{"schema_version":1,"host_id":"host-a","since_ms":0,"until_ms":1800000,"limitations":[],"lanes":[{"process_instance_id":"host-a:7:4102444800000","host_id":"host-a","pid":7,"create_time_ms":4102444800000,"first_observed_ms":4102444805000,"last_observed_ms":4102444810000,"state":"disappeared","disappearance_detected_at_ms":4102444815000,"association":"none","sessions":[],"gaps":[],"limitations":["disappearance_is_not_exit_time"]}]}""",
            diagnostics = """{"diagnostics":[{"rule_id":"rss_growth","assessment":"NO_DIAGNOSTIC","severity":"NONE","explanation":"RSS changed by 0 MiB.","limitations":[]}]}""",
        )
        val database = WatcherDatabase.inMemory()
        val dispatcher = UnconfinedTestDispatcher(testScheduler)
        var localTailReads = 0
        var localBuildReads = 0
        val service = WatcherService.forTests(
            runtime = WatcherRuntime(
                processSource = ProcessSource { emptyList() },
                logSource = object : DaemonLogSource {
                    override fun discover() = emptyList<DaemonLog>()
                    override fun readNewLines(log: DaemonLog) = emptyList<DaemonLogLine>()
                    override fun tailFor(log: DaemonLog): List<String> {
                        localTailReads++
                        return emptyList()
                    }
                },
                aggregator = BuildAggregator(), builds = database, samples = database,
            ),
            buildRepository = database,
            retentionRepository = database,
            settingsRepository = SettingsStore(tmp.resolve("settings.properties")),
            clock = { 1_800_000L },
            pollAction = { PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false) },
            mcpServerFactory = { DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() })) },
            uiDispatcher = dispatcher,
            ioDispatcher = dispatcher,
            daemonBuildSource = DaemonBuildSource { _, _, _ ->
                localBuildReads++
                emptyList()
            },
            remoteFrames = { frames },
        )
        try {
            service.start(backgroundScope)
            service.selectHost(HostTarget.Remote("lab"))
            advanceUntilIdle()
            localTailReads = 0
            localBuildReads = 0
            service.select(7)
            advanceUntilIdle()
            val state = service.liveViewModel.state.value
            val loaded = state.lifecycle as ContextState.Loaded
            val lane = loaded.value.lanes.single()
            assertEquals(4_102_444_800_000L, lane.createTimeMs)
            assertEquals(4_102_444_805_000L, lane.firstObservedMs)
            assertEquals(4_102_444_810_000L, lane.lastObservedMs)
            assertEquals(4_102_444_815_000L, lane.disappearanceDetectedAtMs)
            assertEquals("disappearance_is_not_exit_time", lane.limitations.single())
            assertTrue(state.host is ContextState.Unavailable)
            val diagnostics = state.diagnostics as ContextState.Loaded
            assertEquals("rss_growth", diagnostics.value.single().ruleId)
            assertEquals("NO_DIAGNOSTIC", diagnostics.value.single().assessment)
            assertTrue(frames.paths.any { it.startsWith("/v1/lifecycle?") && it.contains("host_id=host-a") && it.contains("create_time_ms=4102444800000") && it.contains("until_ms=4102444800000") && !it.contains("until_ms=1800000") })
            assertTrue(frames.paths.any { it.startsWith("/v1/diagnostics?") && it.contains("host_id=host-a") && it.contains("until_ms=4102444800000") && it.contains("limit=5000") && !it.contains("until_ms=1800000") })
            assertQuietRemoteDetail(state, ProcessType.GRADLE_DAEMON)
            service.select(8)
            advanceUntilIdle()
            val bazel = service.liveViewModel.state.value
            assertQuietRemoteDetail(bazel, ProcessType.BAZEL_SERVER)
            val bazelLifecycle = bazel.lifecycle as ContextState.Loaded
            assertEquals("disappearance_is_not_exit_time", bazelLifecycle.value.lanes.single().limitations.single())
            assertTrue(frames.paths.any { it.startsWith("/v1/lifecycle?") && it.contains("pid=8") && it.contains("until_ms=4102444800000") })
            assertTrue(frames.paths.any { it.startsWith("/v1/diagnostics?") && it.contains("pid=8") && it.contains("limit=5000") })
            assertEquals(0, localBuildReads)
            assertEquals(0, localTailReads)
        } finally {
            service.stop()
            database.close()
        }
    }

    @Test
    fun `remote diagnose follows the last persist and then the desktop clock`(@TempDir tmp: Path) = runTest {
        val processes = """{"processes":[{"pid":7,"type":"GRADLE_DAEMON","start_time_ms":4102444800000,"command_line":"gradle","rss_memory_mb":1}]}"""
        val lifecycle = """{"schema_version":1,"host_id":"host-a","since_ms":0,"until_ms":1,"limitations":[],"lanes":[]}"""
        val diagnostics = """{"diagnostics":[{"rule_id":"rss_growth","assessment":"NO_DIAGNOSTIC","severity":"NONE","explanation":"RSS changed by 0 MiB.","limitations":[]}]}"""
        val desktopClock = 4_102_444_800_000L
        val cases = listOf(
            """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","last_persisted_at_ms":4102444700000}""" to "until_ms=4102444700000",
            """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1"}""" to "until_ms=$desktopClock",
        )
        for ((health, expectedUntil) in cases) {
            val frames = RoutingFrames(processes, health, lifecycle, diagnostics)
            val database = WatcherDatabase.inMemory()
            val dispatcher = UnconfinedTestDispatcher(testScheduler)
            val service = WatcherService.forTests(
                runtime = WatcherRuntime(
                    processSource = ProcessSource { emptyList() },
                    logSource = object : DaemonLogSource {
                        override fun discover() = emptyList<DaemonLog>()
                        override fun readNewLines(log: DaemonLog) = emptyList<DaemonLogLine>()
                        override fun tailFor(log: DaemonLog) = emptyList<String>()
                    },
                    aggregator = BuildAggregator(), builds = database, samples = database,
                ),
                buildRepository = database,
                retentionRepository = database,
                settingsRepository = SettingsStore(tmp.resolve("settings-${expectedUntil.hashCode()}.properties")),
                clock = { desktopClock },
                pollAction = { PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false) },
                mcpServerFactory = { DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() })) },
                uiDispatcher = dispatcher,
                ioDispatcher = dispatcher,
                remoteFrames = { frames },
            )
            try {
                service.start(backgroundScope)
                service.selectHost(HostTarget.Remote("lab"))
                advanceUntilIdle()
                service.select(7)
                advanceUntilIdle()
                val state = service.liveViewModel.state.value
                assertTrue(state.host is ContextState.Unavailable)
                assertTrue(state.diagnostics is ContextState.Loaded)
                assertTrue(frames.paths.any { it.startsWith("/v1/diagnostics?") && it.contains(expectedUntil) && it.contains("pid=7") && it.contains("create_time_ms=4102444800000") })
                if (expectedUntil.contains("4102444700000")) {
                    assertTrue(frames.paths.none { it.startsWith("/v1/diagnostics?") && it.contains("until_ms=$desktopClock") })
                }
            } finally {
                service.stop()
                database.close()
            }
        }
    }

    private fun assertQuietRemoteDetail(state: io.github.cdsap.daemonitor.ui.live.LiveUiState, type: ProcessType) {
        val selected = state.detail as DetailState.Selected
        assertEquals(type, selected.process.type)
        assertTrue(state.recentBuilds is RecentBuildsState.Unavailable)
        assertEquals(LogTailState.NoLog, state.tailState)
        assertNull(state.daemonLog)
        assertTrue(state.host is ContextState.Unavailable)
        assertTrue(state.capabilities is ContextState.Unavailable)
    }

    @Test
    fun `a silent bridge fails the host within three seconds`(@TempDir tmp: Path) = runBlocking {
        val process = quietPauseProcess()
        val pool = Executors.newCachedThreadPool()
        val dispatcher = pool.asCoroutineDispatcher()
        val database = WatcherDatabase.inMemory()
        val service = remoteDesktop(database, tmp, dispatcher, "silent.properties") { SshFrames(process) }
        try {
            service.start(CoroutineScope(SupervisorJob() + dispatcher))
            val started = System.nanoTime()
            service.selectHost(HostTarget.Remote("lab"))
            withTimeout(6_000) {
                while (service.hostDirectory.state.value.phase != HostPhase.Failed) delay(50)
            }
            val elapsedMs = (System.nanoTime() - started) / 1_000_000
            assertTrue(elapsedMs in 2_500..5_500, "elapsed $elapsedMs")
            assertEquals(SshFrames.TIMED_OUT, service.hostDirectory.state.value.message)
            assertEquals(SshFrames.TIMED_OUT, hostStatus(service.hostDirectory.state.value))
            assertFalse(process.isAlive)
        } finally {
            process.destroyForcibly()
            runCatching { service.stop() }
            database.close()
            pool.shutdownNow()
        }
    }

    @Test
    fun `switching host ends the previous ssh process`(@TempDir tmp: Path) = runBlocking {
        val first = quietPauseProcess()
        val second = quietPauseProcess()
        val firstEntered = CountDownLatch(1)
        val secondEntered = CountDownLatch(1)
        val calls = java.util.concurrent.atomic.AtomicInteger()
        val pool = Executors.newCachedThreadPool()
        val dispatcher = pool.asCoroutineDispatcher()
        val database = WatcherDatabase.inMemory()
        val service = remoteDesktop(database, tmp, dispatcher, "switch.properties") {
            val call = calls.incrementAndGet()
            val process = if (call == 1) first else second
            val entered = if (call == 1) firstEntered else secondEntered
            object : FrameExchange {
                private val frames = SshFrames(process)
                override fun get(path: String): String {
                    entered.countDown()
                    return frames.get(path)
                }
                override fun close() = frames.close()
            }
        }
        try {
            service.start(CoroutineScope(SupervisorJob() + dispatcher))
            service.selectHost(HostTarget.Remote("lab"))
            assertTrue(firstEntered.await(2, TimeUnit.SECONDS))
            Thread.sleep(200)
            val switched = System.nanoTime()
            service.selectHost(HostTarget.Remote("other"))
            assertTrue(first.waitFor(2, TimeUnit.SECONDS))
            assertTrue((System.nanoTime() - switched) / 1_000_000 < 1_500)
            assertTrue(secondEntered.await(2, TimeUnit.SECONDS))
            Thread.sleep(200)
            service.selectHost(HostTarget.ThisMachine)
            assertTrue(second.waitFor(2, TimeUnit.SECONDS))
            assertFalse(first.isAlive)
            assertFalse(second.isAlive)
            assertEquals(HostPhase.Ready, service.hostDirectory.state.value.phase)
        } finally {
            first.destroyForcibly()
            second.destroyForcibly()
            runCatching { service.stop() }
            database.close()
            pool.shutdownNow()
        }
    }

    @Test
    fun `a missing remote core shows the dial error on the host`(@TempDir tmp: Path) = runBlocking {
        val process = stderrExitProcess("dial unix /tmp/daemonitor.sock: connect: no such file or directory")
        val pool = Executors.newCachedThreadPool()
        val dispatcher = pool.asCoroutineDispatcher()
        val database = WatcherDatabase.inMemory()
        val service = remoteDesktop(database, tmp, dispatcher, "dial.properties") { SshFrames(process) }
        try {
            service.start(CoroutineScope(SupervisorJob() + dispatcher))
            service.selectHost(HostTarget.Remote("lab"))
            withTimeout(5_000) {
                while (service.hostDirectory.state.value.phase == HostPhase.Connecting) delay(20)
            }
            val state = service.hostDirectory.state.value
            val message = state.message.orEmpty()
            assertEquals(HostPhase.Failed, state.phase)
            assertTrue(message.contains("dial unix /tmp/daemonitor.sock: connect: no such file or directory"), message)
            assertFalse(message.contains("PRIVATE KEY"))
            assertEquals(message, hostStatus(state))
        } finally {
            process.destroyForcibly()
            runCatching { service.stop() }
            database.close()
            pool.shutdownNow()
        }
    }

    @Test
    fun `openssh hard failures stay failed after the host was ready`(@TempDir tmp: Path) = runTest {
        val phrases = listOf(
            "Host key verification failed.",
            "WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!",
            "Permission denied (publickey).",
        )
        for (phrase in phrases) {
            val frames = GateFrames(phrase)
            val database = WatcherDatabase.inMemory()
            val dispatcher = UnconfinedTestDispatcher(testScheduler)
            val service = remoteDesktop(database, tmp, dispatcher, "hard-${phrase.hashCode()}.properties") { frames }
            try {
                service.start(backgroundScope)
                service.selectHost(HostTarget.Remote("lab"))
                advanceUntilIdle()
                assertEquals(HostPhase.Ready, service.hostDirectory.state.value.phase, phrase)
                frames.fail = true
                advanceTimeBy(2_000)
                runCurrent()
                val state = service.hostDirectory.state.value
                assertEquals(HostPhase.Failed, state.phase, phrase)
                assertEquals(phrase, state.message, phrase)
                assertEquals(phrase, hostStatus(state), phrase)
                assertFalse(phrase.contains("PRIVATE KEY"))
            } finally {
                service.stop()
                database.close()
            }
        }
    }

    @Test
    fun `remote detail reads keep a pinned core and refuse a replacement`(@TempDir tmp: Path) = runTest {
        val client = BuildInfo.current.version
        val processes = """{"processes":[{"pid":7,"type":"GRADLE_DAEMON","start_time_ms":4102444800000,"command_line":"gradle","rss_memory_mb":1}]}"""
        val lifecycle = """{"schema_version":1,"host_id":"host-a","since_ms":0,"until_ms":1,"limitations":[],"lanes":[]}"""
        val diagnostics = """{"diagnostics":[{"rule_id":"rss_growth","assessment":"NO_DIAGNOSTIC","severity":"NONE","explanation":"RSS changed by 0 MiB.","limitations":[]}]}"""
        val pinned = """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}"""
        val matching = """{"version":"$client","host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}"""
        val reconnect = "Core identity changed or unavailable; reconnect required"

        suspend fun TestScope.check(name: String, pinnedHealth: String, detailHealth: String, refused: String?) {
            val frames = MutableRemoteFrames(processes, pinnedHealth, lifecycle, diagnostics)
            val database = WatcherDatabase.inMemory()
            val dispatcher = UnconfinedTestDispatcher(testScheduler)
            val service = WatcherService.forTests(
                runtime = WatcherRuntime(
                    processSource = ProcessSource { emptyList() },
                    logSource = object : DaemonLogSource {
                        override fun discover() = emptyList<DaemonLog>()
                        override fun readNewLines(log: DaemonLog) = emptyList<DaemonLogLine>()
                        override fun tailFor(log: DaemonLog) = emptyList<String>()
                    },
                    aggregator = BuildAggregator(), builds = database, samples = database,
                ),
                buildRepository = database,
                retentionRepository = database,
                settingsRepository = SettingsStore(tmp.resolve("settings-$name.properties")),
                clock = { 1_800_000L },
                pollAction = { PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false) },
                mcpServerFactory = { DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() })) },
                uiDispatcher = dispatcher,
                ioDispatcher = dispatcher,
                remoteFrames = { frames },
            )
            try {
                service.start(backgroundScope)
                service.selectHost(HostTarget.Remote("lab"))
                advanceUntilIdle()
                assertEquals(HostPhase.Ready, service.hostDirectory.state.value.phase, name)
                frames.health = detailHealth
                val before = frames.paths.size
                service.select(7)
                runCurrent()
                val added = frames.paths.drop(before)
                val detailPaths = added.map { it.substringBefore('?') }
                if (refused == null) {
                    assertTrue("/v1/lifecycle" in detailPaths, name)
                    assertTrue("/v1/diagnostics" in detailPaths, name)
                    assertEquals(HostPhase.Ready, service.hostDirectory.state.value.phase, name)
                } else {
                    assertFalse("/v1/lifecycle" in detailPaths, "$name requested $added")
                    assertFalse("/v1/diagnostics" in detailPaths, "$name requested $added")
                    assertEquals(HostPhase.Failed, service.hostDirectory.state.value.phase, name)
                    assertEquals(refused, service.hostDirectory.state.value.message, name)
                }
            } finally {
                service.stop()
                database.close()
            }
        }

        check("omitted", pinned, pinned, null)
        check("matching", matching, matching, null)
        check(
            "version",
            pinned,
            """{"version":"9.9.9","host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}""",
            "core version 9.9.9 does not match client $client",
        )
        check("host", pinned, """{"host_id":"host-b","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}""", reconnect)
        check("instance", pinned, """{"host_id":"host-a","core_instance_id":"core-2","storage_id":"store-1","process_sampled_at_ms":4102444800000}""", reconnect)
        check("storage", pinned, """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-2","process_sampled_at_ms":4102444800000}""", reconnect)
    }

    @Test
    fun `removing another alias preserves ssh and removing the current alias returns Live to local`(@TempDir tmp: Path) = runTest {
        val database = WatcherDatabase.inMemory()
        val frames = GateFrames("unused")
        var closes = 0
        var opens = 0
        val dispatcher = UnconfinedTestDispatcher(testScheduler)
        val service = remoteDesktop(database, tmp, dispatcher, "remove.properties", listOf(sampleProcess(42, 100))) {
            opens++
            object : FrameExchange {
                override fun get(path: String) = frames.get(path)
                override fun close() { closes++ }
            }
        }
        try {
            service.start(backgroundScope)
            service.addSshAlias("lab")
            service.addSshAlias("other")
            service.selectHost(HostTarget.Remote("lab"))
            runCurrent()
            val selected = service.hostDirectory.state.value
            assertEquals(HostPhase.Ready, selected.phase)
            assertEquals(listOf(7L), service.liveViewModel.state.value.processes.map { it.pid })

            service.removeSshAlias("other")
            assertEquals(listOf("lab"), service.hostDirectory.state.value.aliases)
            assertEquals(selected.copy(aliases = listOf("lab")), service.hostDirectory.state.value)
            assertEquals(0, closes)
            advanceTimeBy(2_000)
            runCurrent()
            assertEquals(1, opens)
            assertEquals(listOf(7L), service.liveViewModel.state.value.processes.map { it.pid })

            service.removeSshAlias("lab")
            runCurrent()
            assertEquals(HostTarget.ThisMachine, service.hostDirectory.state.value.target)
            assertEquals(HostPhase.Ready, service.hostDirectory.state.value.phase)
            assertEquals(emptyList(), service.hostDirectory.state.value.aliases)
            assertTrue(service.hostDirectory.state.value.generation > selected.generation)
            assertTrue(closes > 0)
            assertTrue(service.liveViewModel.state.value.processes.isEmpty())
            service.pollSafely()
            assertEquals(listOf(42L), service.liveViewModel.state.value.processes.map { it.pid })
        } finally {
            service.stop()
            database.close()
        }
    }

    private fun remoteDesktop(
        database: WatcherDatabase,
        tmp: Path,
        dispatcher: CoroutineDispatcher,
        settingsName: String,
        localProcesses: List<GradleProcess> = emptyList(),
        frames: (String) -> FrameExchange,
    ) = WatcherService.forTests(
        runtime = WatcherRuntime(
            processSource = ProcessSource { emptyList() },
            logSource = object : DaemonLogSource {
                override fun discover() = emptyList<DaemonLog>()
                override fun readNewLines(log: DaemonLog) = emptyList<DaemonLogLine>()
                override fun tailFor(log: DaemonLog) = emptyList<String>()
            },
            aggregator = BuildAggregator(), builds = database, samples = database,
        ),
        buildRepository = database,
        retentionRepository = database,
        settingsRepository = SettingsStore(tmp.resolve(settingsName)),
        clock = { 1_800_000L },
        pollAction = { PollMonitoring.PollResult(localProcesses, emptyList(), buildsChanged = false) },
        mcpServerFactory = { DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() })) },
        uiDispatcher = dispatcher,
        ioDispatcher = dispatcher,
        remoteFrames = frames,
    )

    private fun service(
        database: WatcherDatabase,
        tmp: Path,
        uiDispatcher: CoroutineDispatcher,
        clock: () -> Long = { 0 },
        updateService: UpdateService = UpdateService(
            checkForUpdate = CheckForUpdate(
                source = UpdateSource { UpdateCheckResult.UpToDate("1.0.3") },
                currentVersion = { "1.0.3" },
            ),
            prepareUpdate = PrepareUpdate(UpdateInstaller { _, _ -> null }),
            applyUpdate = ApplyUpdate(UpdateApplier {}, ProcessExiter {}),
            urlOpener = UrlOpener {},
        ),
        pollAction: suspend () -> PollMonitoring.PollResult,
    ) = WatcherService.forTests(
        runtime = WatcherRuntime(
            processSource = ProcessCollector(),
            logSource = DaemonLogWatcher(),
            aggregator = BuildAggregator(
                sampleProvider = database,
                ambientEnvNames = System.getenv().keys.toSet(),
                logSnippetLimit = with(MonitoringConfig.DEFAULT.logSnippetLimit) {
                    BuildAggregator.LogSnippetLimit(lines = lines, chars = chars)
                },
            ),
            builds = database,
            samples = database,
        ),
        buildRepository = database,
        retentionRepository = database,
        settingsRepository = SettingsStore(tmp.resolve("settings.properties")),
        clock = clock,
        pollAction = pollAction,
        updateService = updateService,
        mcpServerFactory = {
            DaemonitorMcpServer(DefaultDaemonitorQueryService(database, database, ProcessSource { emptyList() }))
        },
        uiDispatcher = uiDispatcher,
        ioDispatcher = uiDispatcher,
        processSampleRepository = database,
    )

    private fun sampleProcess(pid: Long, rssMb: Long) = GradleProcess(
        pid = pid,
        parentPid = 1,
        type = ProcessType.GRADLE_DAEMON,
        commandLine = "java GradleDaemon",
        workingDirectory = "/project",
        projectPath = "/project",
        cpuPercent = 1.0,
        rssMemoryMb = rssMb,
        maxHeapMb = 1024,
        minHeapMb = null,
        gc = "G1",
        startTimeMs = 1,
        status = "RUNNING",
    )

    private fun retainedBuild(buildId: String, pid: Long, startMs: Long) = Build(
        buildId = buildId,
        daemonPid = pid,
        daemonIdentity = "uid-$pid",
        commandLine = null,
        workingDirectory = "/project",
        projectPath = "/project",
        startTimeMs = startMs,
        endTimeMs = startMs + 500,
        durationSeconds = 0.5,
        peakMemoryMb = null,
        avgMemoryMb = null,
        peakCpuPercent = null,
        inferredSource = Source.TERMINAL,
        finalStatus = FinalStatus.SUCCESS,
        logSnippet = null,
    )
}

private class GateFrames(private val failure: String) : FrameExchange {
    @Volatile var fail = false

    override fun get(path: String): String {
        if (fail) error(failure)
        return when {
            path.startsWith("/v1/health") ->
                """{"host_id":"host-a","core_instance_id":"core-1","storage_id":"store-1","process_sampled_at_ms":4102444800000}"""
            path.startsWith("/v1/processes") ->
                """{"processes":[{"pid":7,"type":"GRADLE_DAEMON","start_time_ms":4102444800000,"command_line":"gradle","rss_memory_mb":1}]}"""
            else -> error("unexpected path $path")
        }
    }

    override fun close() = Unit
}

private class MutableRemoteFrames(
    private val processes: String,
    var health: String,
    private val lifecycle: String,
    private val diagnostics: String,
) : FrameExchange {
    val paths = mutableListOf<String>()

    override fun get(path: String): String {
        paths += path
        return when {
            path.startsWith("/v1/processes") -> processes
            path.startsWith("/v1/health") -> health
            path.startsWith("/v1/lifecycle") -> lifecycle
            path.startsWith("/v1/diagnostics") -> diagnostics
            else -> error("unexpected path $path")
        }
    }

    override fun close() = Unit
}
