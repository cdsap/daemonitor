package io.github.cdsap.daemonitor.application

import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Source
import io.github.cdsap.daemonitor.persistence.BuildRepository
import io.github.cdsap.daemonitor.persistence.HistoryRepository
import kotlin.test.Test
import kotlin.test.assertEquals

class DefaultDaemonitorQueryServiceTest {

    @Test
    fun `searchHistory delegates to retained builds`() {
        val builds = FakeBuildRepository(
            listOf(
                build("old", 1_000, project = "/repo/a"),
                build("match", 2_000, project = "/repo/target", status = FinalStatus.FAILED),
            ),
        )
        val queries = DefaultDaemonitorQueryService(builds, FakeProcessSampleQuery(), ProcessSource { emptyList() })

        val result = queries.searchHistory("target", limit = 50)

        assertEquals(listOf("match"), result.map { (it as BuildHistoryEntry).build.buildId })
        assertEquals(FinalStatus.FAILED, (result.single() as BuildHistoryEntry).build.finalStatus)
    }

    @Test
    fun `searchHistory returns an injected mixed history within the bounded limit`() {
        val session = ObservationSessionHistoryEntry(
            name = "session-1",
            hostId = "host-a",
            association = "none",
            startTimeMs = 5_000,
            endTimeMs = 6_000,
            processes = emptyList(),
            buildCount = 1,
            successCount = 1,
            failureCount = 0,
        )
        val buildEntry = BuildHistoryEntry(build("match", 4_000))
        val history = FakeHistoryQuery(listOf(session, buildEntry))
        val queries = DefaultDaemonitorQueryService(
            FakeBuildRepository(),
            FakeProcessSampleQuery(),
            ProcessSource { emptyList() },
            history,
        )

        val limits = listOf(
            Int.MIN_VALUE to 1L,
            0 to 1L,
            1 to 1L,
            50 to 50L,
            200 to 200L,
            999 to 200L,
            Int.MAX_VALUE to 200L,
        )
        for ((limit, expectedLimit) in limits) {
            val result = queries.searchHistory("session", limit = limit)

            assertEquals(listOf(session, buildEntry), result)
            assertEquals("session", history.lastQuery)
            assertEquals(expectedLimit, history.lastLimit, "requested limit: $limit")
        }
    }

    @Test
    fun `legacy history repository supports default limits and application consumers`() {
        val entry = BuildHistoryEntry(build("legacy", 4_000))
        val history: HistoryRepository = object : HistoryRepository {
            override fun searchHistory(query: String, limit: Long): List<HistoryEntry> {
                assertEquals("legacy", query)
                assertEquals(50L, limit)
                return listOf(entry)
            }
        }
        val queries = DefaultDaemonitorQueryService(
            FakeBuildRepository(),
            FakeProcessSampleQuery(),
            ProcessSource { emptyList() },
            history,
        )

        assertEquals(listOf(entry), history.searchHistory("legacy"))
        assertEquals(listOf(entry), queries.searchHistory("legacy", limit = 50))
    }

    @Test
    fun `buildsForProcess matches pid builds and samples`() {
        val builds = FakeBuildRepository(listOf(build("b1", 3_000, pid = 42, project = "/repo/target")))
        val samples = FakeProcessSampleQuery(
            listOf(
                processSample(
                    pid = 42,
                    parentPid = 7,
                    project = "/repo/target",
                    timestampMs = 3_100,
                    commandLine = "java GradleDaemon",
                    cpuPercent = 12.0,
                    rssMemoryMb = 512,
                    maxHeapMb = 2048,
                ),
            ),
        )
        val queries = DefaultDaemonitorQueryService(builds, samples, ProcessSource { emptyList() })

        val result = queries.buildsForProcess("42", limit = 50)

        assertEquals("42", result.process)
        assertEquals(listOf("b1"), result.matchedBuilds.map { it.buildId })
        assertEquals(listOf(42L), result.matchedProcessSamples.map { it.pid })
        assertEquals("java GradleDaemon", result.matchedProcessSamples.single().commandLine)
        assertEquals(512L, result.matchedProcessSamples.single().rssMemoryMb)
        assertEquals(2048L, result.matchedProcessSamples.single().maxHeapMb)
    }

    @Test
    fun `buildsForProcess text match filters recent samples`() {
        val builds = FakeBuildRepository(listOf(build("keep", 4_000, project = "/repo/target")))
        val samples = FakeProcessSampleQuery(
            listOf(
                processSample(pid = 10, project = "/repo/target", timestampMs = 4_100),
                processSample(pid = 11, project = "/repo/other", timestampMs = 4_200),
            ),
        )
        val queries = DefaultDaemonitorQueryService(builds, samples, ProcessSource { emptyList() })

        val result = queries.buildsForProcess("target", limit = 50)

        assertEquals(listOf("keep"), result.matchedBuilds.map { it.buildId })
        assertEquals(listOf(10L), result.matchedProcessSamples.map { it.pid })
    }

    @Test
    fun `currentProcesses uses process source`() {
        val process = gradleProcess(pid = 99, project = "/repo", type = ProcessType.KOTLIN_DAEMON)
        val queries = DefaultDaemonitorQueryService(
            FakeBuildRepository(),
            FakeProcessSampleQuery(),
            ProcessSource { listOf(process) },
        )

        assertEquals(listOf(99L), queries.currentProcesses().map { it.pid })
    }

    @Test
    fun `query limits are bounded before repository calls`() {
        val builds = FakeBuildRepository()
        val samples = FakeProcessSampleQuery()
        val queries = DefaultDaemonitorQueryService(builds, samples, ProcessSource { emptyList() })

        queries.searchHistory("", limit = 0)
        assertEquals(1L, builds.lastSearchLimit)

        queries.buildsForProcess("42", limit = 999)
        assertEquals(200L, builds.lastFindByDaemonLimit)
        assertEquals(200L, samples.lastFindByPidLimit)

        queries.buildsForProcess("target", limit = 999)
        assertEquals(200L, builds.lastSearchLimit)
        assertEquals(200L, samples.lastRecentSamplesLimit)
    }

    private fun build(
        id: String,
        startMs: Long,
        pid: Long = 1,
        project: String = "/repo",
        status: FinalStatus = FinalStatus.SUCCESS,
    ) = Build(
        buildId = id,
        daemonPid = pid,
        daemonIdentity = "uid-$pid",
        commandLine = "gradlew build",
        workingDirectory = project,
        projectPath = project,
        startTimeMs = startMs,
        endTimeMs = startMs + 1000,
        durationSeconds = 1.0,
        peakMemoryMb = 700,
        avgMemoryMb = 600,
        peakCpuPercent = 50.0,
        inferredSource = Source.TERMINAL,
        finalStatus = status,
        logSnippet = "BUILD ${if (status == FinalStatus.SUCCESS) "SUCCESSFUL" else "FAILED"}",
        agent = null,
        agentProvider = null,
    )

    private fun gradleProcess(
        pid: Long,
        project: String,
        type: ProcessType = ProcessType.GRADLE_DAEMON,
    ) = GradleProcess(
        pid = pid,
        parentPid = 1,
        type = type,
        commandLine = "java $type",
        workingDirectory = project,
        projectPath = project,
        cpuPercent = 1.0,
        rssMemoryMb = 256,
        maxHeapMb = 1024,
        minHeapMb = null,
        gc = null,
        startTimeMs = 1,
        status = "RUNNING",
    )

    private fun processSample(
        pid: Long,
        project: String,
        timestampMs: Long,
        type: ProcessType = ProcessType.GRADLE_DAEMON,
        commandLine: String = "java $type",
        parentPid: Long = 1,
        cpuPercent: Double? = 1.0,
        rssMemoryMb: Long = 256,
        maxHeapMb: Long? = 1024,
    ) = ProcessSampleView(
        timestampMs = timestampMs,
        pid = pid,
        parentPid = parentPid,
        processType = type,
        commandLine = commandLine,
        workingDirectory = project,
        projectPath = project,
        cpuPercent = cpuPercent,
        rssMemoryMb = rssMemoryMb,
        maxHeapMb = maxHeapMb,
        status = "RUNNING",
    )

    private class FakeBuildRepository(
        private val stored: List<Build> = emptyList(),
    ) : BuildRepository {
        var lastSearchLimit: Long? = null
        var lastFindByDaemonLimit: Long? = null

        override fun save(build: Build) = error("not used")

        override fun recent(): List<Build> = stored

        override fun search(query: String, limit: Long): List<Build> {
            lastSearchLimit = limit
            val needle = query.trim()
            if (needle.isEmpty()) return stored.take(limit.toInt())
            return stored.filter { build ->
                build.projectPath?.contains(needle, ignoreCase = true) == true ||
                    build.workingDirectory?.contains(needle, ignoreCase = true) == true ||
                    build.commandLine?.contains(needle, ignoreCase = true) == true ||
                    build.buildId.contains(needle, ignoreCase = true)
            }.take(limit.toInt())
        }

        override fun findByDaemon(pid: Long, limit: Long): List<Build> {
            lastFindByDaemonLimit = limit
            return stored.filter { it.daemonPid == pid }.take(limit.toInt())
        }

        override fun distinctProjects(): List<String> = error("not used")
    }

    private class FakeHistoryQuery(
        private val stored: List<HistoryEntry>,
    ) : HistoryQuery {
        var lastQuery: String? = null
        var lastLimit: Long? = null

        override fun searchHistory(query: String, limit: Long): List<HistoryEntry> {
            lastQuery = query
            lastLimit = limit
            return stored
        }
    }

    private class FakeProcessSampleQuery(
        private val stored: List<ProcessSampleView> = emptyList(),
    ) : ProcessSampleQuery {
        var lastFindByPidLimit: Long? = null
        var lastRecentSamplesLimit: Long? = null

        override fun recentSamples(limit: Long): List<ProcessSampleView> {
            lastRecentSamplesLimit = limit
            return stored.sortedByDescending { it.timestampMs }.take(limit.toInt())
        }

        override fun findByPid(pid: Long, limit: Long): List<ProcessSampleView> {
            lastFindByPidLimit = limit
            return stored.filter { it.pid == pid }.take(limit.toInt())
        }
    }
}
