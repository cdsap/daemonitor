package io.github.cdsap.daemonitor.application

import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.domain.BuildAggregator
import io.github.cdsap.daemonitor.domain.BuildCorrelator
import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.BuildEvent
import io.github.cdsap.daemonitor.domain.model.BuildStart
import io.github.cdsap.daemonitor.domain.model.BusyMark
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.IdleMark
import io.github.cdsap.daemonitor.domain.model.Outcome
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Source
import java.nio.file.Path
import java.time.Instant
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class PollMonitoringTest {
    @Test
    fun `Store host attributes only the active daemon and saves completed history without duplicate samples`(
        @org.junit.jupiter.api.io.TempDir tmp: Path,
    ) {
        val path = tmp.resolve("history.db")
        val samples = RecordingSampleWriter()
        val daemon = gradleDaemon(42).copy(projectPath = null)
        val log = DaemonLog(42, "9.6.1", tmp.resolve("daemon-42.out.log"))
        val logs = FakeDaemonLogSource(listOf(log), mapOf(42L to listOf(
            rawLine(BusyMark(1_000)), rawLine(BuildStart(1_001, "build-1", "/project")),
        )))
        io.github.cdsap.daemonitor.store.WatcherDatabase.open(path).use { db ->
            val aggregator = BuildAggregator()
            val runtime = io.github.cdsap.daemonitor.WatcherRuntime(
                processSource = FakeProcessSource(listOf(daemon)), logSource = logs,
                samples = samples, builds = db, aggregator = aggregator,
                mode = MonitoringMode.HostGradleLogs, clock = { 5000L }, retainedBuilds = db::recent,
            )
            assertEquals("/project", runtime.pollOnce().processes.single().projectPath)
            assertEquals(null, aggregator.activeProject(42, 2000))
            logs.linesByPid = mapOf(42L to listOf(rawLine(Outcome(true, 1.0)), rawLine(IdleMark(1_003))))
            val result = runtime.pollOnce()
            assertTrue(result.buildsChanged)
            assertEquals(null, result.processes.single().projectPath)
            assertTrue(samples.saved.isEmpty())
        }
        io.github.cdsap.daemonitor.store.WatcherDatabase.open(path).use { db ->
            assertEquals("/project", db.recent().single().projectPath)
        }
    }


    private fun rawLine(event: BuildEvent): DaemonLogLine {
        val prefix = eventTimestamp(event)?.let { LOG_TIMESTAMP.format(Instant.ofEpochMilli(it).atOffset(ZoneOffset.UTC)) }
        val text = when (event) {
            is BusyMark -> "$prefix [INFO] [Daemon] Marking the daemon as busy"
            is IdleMark -> "$prefix [INFO] [Daemon] Marking the daemon as idle"
            is BuildStart -> "$prefix [INFO] [Daemon] Daemon is about to start building Build{id=${event.buildId}, currentDir=${event.currentDir}}"
            is Outcome -> "BUILD ${if (event.success) "SUCCESSFUL" else "FAILED"} in ${event.durationSeconds}s"
            else -> error("Test fixture does not need ${event::class.simpleName}")
        }
        return DaemonLogLine(text)
    }

    private fun eventTimestamp(event: BuildEvent): Long? = when (event) {
        is BusyMark -> event.timestampMs
        is IdleMark -> event.timestampMs
        is BuildStart -> event.timestampMs
        else -> null
    }

    companion object {
        private val LOG_TIMESTAMP = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss.SSSZ")
    }

    @Test
    fun `pollOnce accepts a lightweight build correlator`() {
        val process = gradleDaemon(pid = 42)
        val log = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        val correlator = RecordingBuildCorrelator()
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            linesByPid = mapOf(42L to listOf(DaemonLogLine("line"))),
        )
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(listOf(process)),
            logSource = logSource,
            builds = RecordingBuildWriter(),
            samples = RecordingSampleWriter(),
            aggregator = correlator,
            retentionPolicy = RetentionPolicy.DEFAULT,
            retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
        )

        monitoring.pollOnce()

        assertEquals(listOf(42L to "line"), correlator.logLines)
    }

    @Test
    fun `pollOnce persists samples and builds through repository ports only`() {
        val process = gradleDaemon(pid = 42)
        val log = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        val processSource = FakeProcessSource(listOf(process))
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            linesByPid = mapOf(
                42L to listOf(
                    rawLine(BusyMark(1_000)),
                    rawLine(BuildStart(1_001, "build-1", "/project")),
                    rawLine(Outcome(success = true, durationSeconds = 1.0)),
                    rawLine(IdleMark(1_003)),
                ),
            ),
        )
        val builds = RecordingBuildWriter()
        val samples = RecordingSampleWriter()
        val monitoring = PollMonitoring(
            processSource = processSource,
            logSource = logSource,
            samples = samples,
            buildProcessingMode = MonitoringMode.Local.buildProcessingMode(
                builds = builds,
                aggregator = BuildAggregator(),
                retentionPolicy = RetentionPolicy.DEFAULT,
                retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
                clock = { 5_000 },
            ),
            clock = { 5_000 },
        )

        val result = monitoring.pollOnce()

        assertEquals(listOf(process), result.processes)
        assertEquals(listOf(log), result.daemonLogs)
        assertTrue(result.buildsChanged)
        assertEquals(listOf(process to 5_000L), samples.saved)
        assertEquals(listOf("build-1"), builds.saved.map { it.buildId })
        assertEquals(1, processSource.calls)
        assertEquals(1, logSource.discoverCalls)
        assertEquals(listOf(log), logSource.readCalls)
    }

    @Test
    fun `custom retention policy skips stale builds`() {
        val day = RetentionPolicy.MILLIS_PER_DAY
        val now = 100L * day
        val oldStart = now - 3 * day
        val log = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            linesByPid = mapOf(
                42L to listOf(
                    rawLine(BusyMark(oldStart)),
                    rawLine(BuildStart(oldStart + 1, "aged-build", "/project")),
                    rawLine(Outcome(success = true, durationSeconds = 1.0)),
                    rawLine(IdleMark(oldStart + 1_000)),
                ),
            ),
        )
        val builds = RecordingBuildWriter()
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(emptyList()),
            logSource = logSource,
            builds = builds,
            samples = RecordingSampleWriter(),
            aggregator = BuildAggregator(),
            retentionPolicy = RetentionPolicy(
                defaultDays = 7,
                minDays = 1,
                maxDays = 2,
                presets = listOf(1, 2),
            ),
            retentionDays = { 7 },
            clock = { now },
        )

        val result = monitoring.pollOnce()

        assertFalse(result.buildsChanged)
        assertTrue(builds.saved.isEmpty())
    }

    @Test
    fun `tailFor reads from the daemon log port`() {
        val log = DaemonLog(pid = 7, gradleVersion = "9.0", path = Path.of("/tmp/daemon-7.out.log"))
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            tails = mapOf(log to listOf("line-a", "line-b")),
        )
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(emptyList()),
            logSource = logSource,
            builds = RecordingBuildWriter(),
            samples = RecordingSampleWriter(),
            aggregator = BuildAggregator(),
            retentionPolicy = RetentionPolicy.DEFAULT,
            retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
        )

        assertEquals(DaemonLogTailResult.Lines(listOf("line-a", "line-b")), monitoring.tailFor(listOf(log), pid = 7))
        assertEquals(DaemonLogTailResult.NoLog, monitoring.tailFor(listOf(log), pid = 99))
    }

    @Test
    fun `tailFor surfaces log-source failures distinctly from missing logs`() {
        val log = DaemonLog(pid = 7, gradleVersion = "9.0", path = Path.of("/tmp/daemon-7.out.log"))
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            tails = mapOf(log to listOf("unused")),
            tailFailure = IllegalStateException("socket unavailable"),
        )
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(emptyList()),
            logSource = logSource,
            builds = RecordingBuildWriter(),
            samples = RecordingSampleWriter(),
            aggregator = BuildAggregator(),
            retentionPolicy = RetentionPolicy.DEFAULT,
            retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
        )

        assertEquals(
            DaemonLogTailResult.Error("IllegalStateException"),
            monitoring.tailFor(listOf(log), pid = 7),
        )
        assertEquals(DaemonLogTailResult.NoLog, monitoring.tailFor(listOf(log), pid = 99))
    }

    @Test
    fun `pollOnce only reads tails for live or previously known gradle daemons`() {
        val live = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        val historical = DaemonLog(pid = 99, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-99.out.log"))
        val logSource = FakeDaemonLogSource(
            logs = listOf(live, historical),
            linesByPid = mapOf(
                42L to listOf(
                    rawLine(BusyMark(1_000)),
                    rawLine(BuildStart(1_001, "build-1", "/project")),
                    rawLine(Outcome(success = true, durationSeconds = 1.0)),
                    rawLine(IdleMark(1_003)),
                ),
                99L to listOf(
                    rawLine(BusyMark(1_000)),
                    rawLine(BuildStart(1_001, "stale", "/old")),
                    rawLine(IdleMark(1_003)),
                ),
            ),
        )
        val builds = RecordingBuildWriter()
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(listOf(gradleDaemon(pid = 42))),
            logSource = logSource,
            builds = builds,
            samples = RecordingSampleWriter(),
            aggregator = BuildAggregator(),
            retentionPolicy = RetentionPolicy.DEFAULT,
            retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
            clock = { 5_000 },
        )

        val result = monitoring.pollOnce()

        assertEquals(listOf(live, historical), result.daemonLogs)
        assertEquals(listOf(live), logSource.readCalls)
        assertEquals(listOf("build-1"), builds.saved.map { it.buildId })
    }

    @Test
    fun `pollOnce still reads a daemon that just left the live set`() {
        val log = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            linesByPid = mapOf(
                42L to listOf(
                    rawLine(BusyMark(1_000)),
                    rawLine(BuildStart(1_001, "build-1", "/project")),
                ),
            ),
        )
        val builds = RecordingBuildWriter()
        val processSource = FakeProcessSource(listOf(gradleDaemon(pid = 42)))
        val monitoring = PollMonitoring(
            processSource = processSource,
            logSource = logSource,
            builds = builds,
            samples = RecordingSampleWriter(),
            aggregator = BuildAggregator(),
            retentionPolicy = RetentionPolicy.DEFAULT,
            retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
            clock = { 5_000 },
        )

        monitoring.pollOnce()
        assertEquals(listOf(log), logSource.readCalls)

        processSource.processes = emptyList()
        logSource.linesByPid = mapOf(
            42L to listOf(
                rawLine(Outcome(success = true, durationSeconds = 1.0)),
                rawLine(IdleMark(2_000)),
            ),
        )
        logSource.readCalls.clear()
        val second = monitoring.pollOnce()

        assertEquals(listOf(log), logSource.readCalls)
        assertTrue(second.buildsChanged)
        assertEquals(listOf("build-1"), builds.saved.map { it.buildId })
    }

    @Test
    fun `pollOnce imports remote builds and skips log re-aggregation`() {
        val day = RetentionPolicy.MILLIS_PER_DAY
        val now = 100L * day
        val log = DaemonLog(pid = 42, gradleVersion = "8.14.3", path = Path.of("/tmp/daemon-42.out.log"))
        val logSource = FakeDaemonLogSource(
            logs = listOf(log),
            linesByPid = mapOf(
                42L to listOf(
                    rawLine(BusyMark(1_000)),
                    rawLine(BuildStart(1_001, "ignored", "/project")),
                    rawLine(IdleMark(1_003)),
                ),
            ),
        )
        val remote = Build(
            buildId = "go-build-1",
            daemonPid = 42,
            daemonIdentity = null,
            commandLine = null,
            workingDirectory = "/project",
            projectPath = "/project",
            startTimeMs = now - day,
            endTimeMs = now - day + 1_000,
            durationSeconds = 1.0,
            peakMemoryMb = 256,
            avgMemoryMb = 200,
            peakCpuPercent = 10.0,
            inferredSource = Source.IDE,
            finalStatus = FinalStatus.SUCCESS,
            logSnippet = "BUILD SUCCESSFUL",
        )
        val stale = remote.copy(
            buildId = "stale-build",
            startTimeMs = now - 3 * day,
            endTimeMs = now - 3 * day + 1_000,
        )
        val builds = RecordingBuildWriter()
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(listOf(gradleDaemon(pid = 42))),
            logSource = logSource,
            samples = RecordingSampleWriter(),
            buildProcessingMode = MonitoringMode.RemoteBuilds(object : BuildSource {
                override fun recentBuilds(limit: Int) = listOf(remote, stale)
            }).buildProcessingMode(
                builds = builds,
                aggregator = BuildAggregator(),
                retentionPolicy = RetentionPolicy(
                    defaultDays = 7,
                    minDays = 1,
                    maxDays = 2,
                    presets = listOf(1, 2),
                ),
                retentionDays = { 7 },
                clock = { now },
            ),
            clock = { now },
        )

        val first = monitoring.pollOnce()
        assertTrue(first.buildsChanged)
        assertTrue(logSource.readCalls.isEmpty())
        assertEquals(listOf("go-build-1"), builds.saved.map { it.buildId })

        builds.saved.clear()
        val second = monitoring.pollOnce()
        assertFalse(second.buildsChanged)
        assertEquals(listOf("go-build-1"), builds.saved.map { it.buildId })
    }

    @Test
    fun `HTTP browsing never saves remote samples or imports builds`() {
        val samples = RecordingSampleWriter()
        val builds = RecordingBuildWriter()
        val logSource = FakeDaemonLogSource(emptyList())
        var reads = 0
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(listOf(gradleDaemon(pid = 7))),
            logSource = logSource,
            samples = samples,
            buildProcessingMode = MonitoringMode.HttpReadOnly(object : BuildSource {
                override fun recentBuilds(limit: Int): List<Build> { reads++; return emptyList() }
            }).buildProcessingMode(
                builds = builds, aggregator = BuildAggregator(),
                retentionPolicy = RetentionPolicy.DEFAULT,
                retentionDays = { 7 }, clock = { 5_000 },
            ),
        )
        monitoring.pollOnce()
        assertEquals(1, reads)
        assertTrue(samples.saved.isEmpty())
        assertTrue(builds.saved.isEmpty())
        assertTrue(logSource.readCalls.isEmpty())
    }

    @Test
    fun `shared core db skips sample persistence and remote build import`() {
        val samples = RecordingSampleWriter()
        val builds = RecordingBuildWriter()
        val logSource = FakeDaemonLogSource(emptyList())
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(listOf(gradleDaemon(pid = 7))),
            logSource = logSource,
            samples = samples,
            buildProcessingMode = MonitoringMode.SharedCoreOwnedPersistence.buildProcessingMode(
                builds = builds,
                aggregator = BuildAggregator(),
                retentionPolicy = RetentionPolicy.DEFAULT,
                retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
                clock = { 5_000 },
            ),
            clock = { 5_000 },
        )

        val result = monitoring.pollOnce()
        assertEquals(1, result.processes.size)
        assertTrue(samples.saved.isEmpty())
        assertTrue(builds.saved.isEmpty())
        assertFalse(result.buildsChanged)
        assertTrue(logSource.readCalls.isEmpty())
    }

    @Test
    fun `shared core owned persistence signals buildsChanged when retained SQL history grows`() {
        val retained = mutableListOf<Build>()
        val monitoring = PollMonitoring(
            processSource = FakeProcessSource(listOf(gradleDaemon(pid = 7))),
            logSource = FakeDaemonLogSource(emptyList()),
            samples = RecordingSampleWriter(),
            buildProcessingMode = MonitoringMode.SharedCoreOwnedPersistence.buildProcessingMode(
                builds = RecordingBuildWriter(),
                aggregator = BuildAggregator(),
                retentionPolicy = RetentionPolicy.DEFAULT,
                retentionDays = { RetentionPolicy.DEFAULT.defaultDays },
                clock = { 5_000 },
                retainedBuilds = { retained.toList() },
            ),
            clock = { 5_000 },
        )

        assertFalse(monitoring.pollOnce().buildsChanged)

        retained += Build(
            buildId = "live-finish-1",
            daemonPid = 7,
            daemonIdentity = "uid-7",
            commandLine = null,
            workingDirectory = "/project",
            projectPath = "/project",
            startTimeMs = 4_000,
            endTimeMs = 4_500,
            durationSeconds = 0.5,
            peakMemoryMb = null,
            avgMemoryMb = null,
            peakCpuPercent = null,
            inferredSource = Source.TERMINAL,
            finalStatus = FinalStatus.SUCCESS,
            logSnippet = null,
        )

        assertTrue(monitoring.pollOnce().buildsChanged)
        assertFalse(monitoring.pollOnce().buildsChanged)
    }

    private fun gradleDaemon(pid: Long) = GradleProcess(
        pid = pid,
        parentPid = 1,
        type = ProcessType.GRADLE_DAEMON,
        commandLine = "java GradleDaemon",
        workingDirectory = "/project",
        projectPath = "/project",
        cpuPercent = 1.0,
        rssMemoryMb = 128,
        maxHeapMb = 512,
        minHeapMb = null,
        gc = null,
        startTimeMs = 1,
        status = "RUNNING",
    )

    private class FakeProcessSource(
        var processes: List<GradleProcess>,
    ) : ProcessSource {
        var calls = 0
            private set

        override fun currentProcesses(): List<GradleProcess> {
            calls += 1
            return processes
        }
    }

    private class FakeDaemonLogSource(
        private val logs: List<DaemonLog>,
        var linesByPid: Map<Long, List<DaemonLogLine>> = emptyMap(),
        private val tails: Map<DaemonLog, List<String>> = emptyMap(),
        private val tailFailure: Throwable? = null,
    ) : DaemonLogSource {
        var discoverCalls = 0
            private set
        val readCalls = mutableListOf<DaemonLog>()

        override fun discover(): List<DaemonLog> {
            discoverCalls += 1
            return logs
        }

        override fun readNewLines(log: DaemonLog): List<DaemonLogLine> {
            readCalls += log
            return linesByPid[log.pid].orEmpty()
        }

        override fun tailFor(log: DaemonLog): List<String> {
            tailFailure?.let { throw it }
            return tails[log].orEmpty()
        }
    }

    private class RecordingBuildWriter : BuildWriter {
        val saved = mutableListOf<Build>()
        override fun save(build: Build) {
            saved += build
        }
    }

    private class RecordingSampleWriter : ProcessSampleWriter {
        val saved = mutableListOf<Pair<GradleProcess, Long>>()
        override fun save(sample: GradleProcess, timestampMs: Long) {
            saved += sample to timestampMs
        }
    }

    private class RecordingBuildCorrelator : BuildCorrelator {
        val logLines = mutableListOf<Pair<Long, String>>()

        override fun onEvents(daemonPid: Long, events: List<BuildEvent>): List<Build> = emptyList()

        override fun onLogLine(daemonPid: Long, line: String, event: BuildEvent?): List<Build> {
            logLines += daemonPid to line
            return emptyList()
        }

        override fun onDaemonGone(daemonPid: Long): Build? = null
    }
}
