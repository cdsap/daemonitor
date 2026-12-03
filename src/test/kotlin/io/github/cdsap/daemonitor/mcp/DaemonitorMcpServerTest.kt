package io.github.cdsap.daemonitor.mcp

import io.github.cdsap.daemonitor.application.BazelBuildDetailsQuery
import io.github.cdsap.daemonitor.application.BazelBuildDetailsRecord
import io.github.cdsap.daemonitor.application.DefaultDaemonitorQueryService
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.BuildTool
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Source
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonBoolean
import io.github.cdsap.daemonitor.json.JsonNull
import io.github.cdsap.daemonitor.json.JsonNumber
import io.github.cdsap.daemonitor.json.JsonObject
import io.github.cdsap.daemonitor.json.JsonString
import io.github.cdsap.daemonitor.json.jsonObject
import io.github.cdsap.daemonitor.store.WatcherDatabase
import java.nio.file.Path
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class DaemonitorMcpServerTest {

    @Test
    fun `lists read-only daemonitor tools`(@TempDirArg tmp: Path) {
        val server = server(tmp)

        val result = server.request("tools/list").result()
        val tools = result.array("tools")!!.values.filterIsInstance<JsonObject>()

        assertEquals(
            listOf(
                "daemonitor_builds_for_process",
                "daemonitor_search_history",
                "daemonitor_current_processes",
            ),
            tools.map { it.string("name") },
        )
        assertTrue(tools.all { it.obj("annotations")?.values?.get("readOnlyHint") == JsonBoolean(true) })
    }

    @Test
    fun `search history returns retained builds from sql`(@TempDirArg tmp: Path) {
        val db = WatcherDatabase.open(tmp.resolve("watcher.db"))
        db.insertBuild(build("old", 1_000, project = "/repo/a", status = FinalStatus.SUCCESS))
        db.insertBuild(build("match", 2_000, project = "/repo/target", status = FinalStatus.FAILED))
        val server = DaemonitorMcpServer(queryService(db, emptyList()))

        val payload = server.callTool(
            "daemonitor_search_history",
            jsonObject("query" to JsonString("target")),
        )

        val builds = payload.array("builds")!!.values.filterIsInstance<JsonObject>()
        assertEquals(listOf("match"), builds.map { it.string("buildId") })
        assertEquals("FAILED", builds.single().string("finalStatus"))
        assertEquals("EXACT", builds.single().string("daemonIdentityConfidence"))
    }

    @Test
    fun `history JSON marks rows without daemon identity as unknown`(@TempDirArg tmp: Path) {
        val db = WatcherDatabase.open(tmp.resolve("watcher.db"))
        db.insertBuild(build("legacy", 1_000, identity = null))
        val server = DaemonitorMcpServer(queryService(db, emptyList()))

        val payload = server.callTool(
            "daemonitor_search_history",
            jsonObject("query" to JsonString("legacy")),
        )

        val row = payload.array("builds")!!.values.single() as JsonObject
        assertEquals(null, row.string("daemonIdentity"))
        assertEquals("UNKNOWN", row.string("daemonIdentityConfidence"))
    }

    @Test
    fun `search history returns persisted observation RSS rollups`(@TempDirArg tmp: Path) {
        val path = tmp.resolve("watcher.db")
        WatcherDatabase.open(path).close()
        java.sql.DriverManager.getConnection("jdbc:sqlite:${path.toAbsolutePath()}").use { connection ->
            connection.createStatement().use { statement ->
                statement.executeUpdate("INSERT INTO observation_sessions(name, host_id, association, opened_at_ms, closed_at_ms) VALUES ('session-1', 'host-a', 'confirmed', 1000, 2000)")
                statement.executeUpdate("INSERT INTO observation_session_process_summaries(session_name, host_id, pid, start_time_ms, process_type, sample_count, first_rss_mb, peak_rss_mb, last_rss_mb, delta_rss_mb, association) VALUES ('session-1', 'host-a', 42, 900, 'GRADLE_DAEMON', 3, 200, 300, 250, 50, 'confirmed')")
            }
        }
        val server = DaemonitorMcpServer(queryService(WatcherDatabase.open(path), emptyList()))

        val payload = server.callTool("daemonitor_search_history", jsonObject())
        val session = payload.array("history")!!.values.filterIsInstance<JsonObject>().single()

        assertEquals("observationSession", session.string("kind"))
        assertEquals(300L, session.long("peakRssMb"))
        assertEquals(300L, session.long("totalPeakRssMb"))
        assertEquals(300L, session.array("processes")!!.values.single().let { (it as JsonObject).long("peakRssMb") })
    }

    @Test
    fun `builds for process matches daemon pid and samples`(@TempDirArg tmp: Path) {
        val db = WatcherDatabase.open(tmp.resolve("watcher.db"))
        db.save(build("b1", 3_000, pid = 42, project = "/repo/target"))
        db.save(
            GradleProcess(
                pid = 42,
                parentPid = 7,
                type = ProcessType.GRADLE_DAEMON,
                commandLine = "java GradleDaemon",
                workingDirectory = "/repo/target",
                projectPath = "/repo/target",
                cpuPercent = 12.0,
                rssMemoryMb = 512,
                maxHeapMb = 2048,
                minHeapMb = null,
                gc = "G1",
                jit = io.github.cdsap.daemonitor.domain.model.JvmJitMetrics(17, 0, null, 1.23456789),
                classes = io.github.cdsap.daemonitor.domain.model.JvmClassMetrics(17, 3, 20, null),
                youngGcTimeSeconds = 0.0,
                fullGcTimeSeconds = 0.123456789,
                startTimeMs = 1_000,
                status = "RUNNING",
                liveHeap = io.github.cdsap.daemonitor.domain.model.LiveJvmHeap(
                    usedMb = 300,
                    committedMb = 400,
                    maxMb = 2048,
                    sampledAtMs = 3_100,
                    available = true,
                ),
            ),
            timestampMs = 3_100,
        )
        val server = DaemonitorMcpServer(queryService(db, emptyList()))

        val payload = server.callTool(
            "daemonitor_builds_for_process",
            jsonObject("process" to JsonString("42")),
        )

        assertEquals(listOf("b1"), payload.array("matchedBuilds")!!.values.map { (it as JsonObject).string("buildId") })
        val samples = payload.array("matchedProcessSamples")!!.values.filterIsInstance<JsonObject>()
        assertEquals(listOf(42L), samples.map { it.long("pid") })
        assertEquals("GRADLE_DAEMON", samples.single().string("processType"))
        assertEquals(300L, samples.single().long("heapUsedMb"))
        assertEquals(1_000L, samples.single().long("startTimeMs"))
        assertEquals(0.0, samples.single().number("youngGcTimeSeconds"))
        assertEquals(0.123456789, samples.single().number("fullGcTimeSeconds"))
        assertEquals(JsonNull, samples.single().values["concurrentGcTimeSeconds"])
        val jit = samples.single().values["jit"] as JsonObject
        assertEquals(17L, jit.long("compiledCount"))
        assertEquals(0L, jit.long("failedCount"))
        assertEquals(JsonNull, jit.values["invalidCount"])
        assertEquals(1.23456789, jit.number("compilationTimeSeconds"))
        val classes = samples.single().values["classes"] as JsonObject
        assertEquals(17L, classes.long("loaded"))
        assertEquals(3L, classes.long("unloadedTotal"))
        assertEquals(20L, classes.long("loadedTotal"))
        assertEquals(JsonBoolean(true), samples.single().values["heapAvailable"])
        assertEquals(
            setOf(
                "startTimeMs", "jit", "classes", "youngGcTimeSeconds", "fullGcTimeSeconds",
                "concurrentGcTimeSeconds", "totalGcTimeSeconds",
                "timestampMs",
                "pid",
                "parentPid",
                "processType",
                "commandLine",
                "workingDirectory",
                "projectPath",
                "cpuPercent",
                "rssMemoryMb",
                "maxHeapMb",
                "heapUsedMb",
                "heapCommittedMb",
                "heapMaxMb",
                "heapSampledAtMs",
                "heapAvailable",
                "status",
            ),
            samples.single().values.keys,
        )
    }

    @Test
    fun `current processes uses injected collector data`(@TempDirArg tmp: Path) {
        val server = server(
            tmp = tmp,
            currentProcesses = listOf(
                GradleProcess(
                    pid = 99,
                    parentPid = 1,
                    type = ProcessType.KOTLIN_DAEMON,
                    commandLine = "java KotlinCompileDaemon",
                    workingDirectory = "/repo",
                    projectPath = "/repo",
                    cpuPercent = null,
                    rssMemoryMb = 384,
                    maxHeapMb = null,
                    minHeapMb = null,
                    gc = null,
                    startTimeMs = 10,
                    status = "SLEEPING",
                    automated = false,
                ),
            ),
        )

        val payload = server.callTool("daemonitor_current_processes", jsonObject())

        val processes = payload.array("processes")!!.values.filterIsInstance<JsonObject>()
        assertEquals(99L, processes.single().long("pid"))
        assertEquals("KOTLIN_DAEMON", processes.single().string("processType"))
        assertEquals(JsonBoolean(false), processes.single().values["heapAvailable"])
        assertEquals(JsonNull, processes.single().values["heapUsedMb"])
    }

    @Test
    fun `current processes redacts sensitive command-line tokens`(@TempDirArg tmp: Path) {
        val secret = "supersecret-live-token"
        val server = server(
            tmp = tmp,
            currentProcesses = listOf(
                GradleProcess(
                    pid = 77,
                    parentPid = 1,
                    type = ProcessType.GRADLE_DAEMON,
                    commandLine =
                        "/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home/bin/java " +
                            "-javaagent:/Users/dev/.gradle/agents/gradle-agent.jar " +
                            "org.gradle.launcher.daemon.bootstrap.GradleDaemon " +
                            "-Psigning.password=$secret -Dapi.token=$secret",
                    workingDirectory = "/repo",
                    projectPath = "/repo",
                    cpuPercent = null,
                    rssMemoryMb = 512,
                    maxHeapMb = 2048,
                    minHeapMb = null,
                    gc = "G1",
                    startTimeMs = 10,
                    status = "RUNNING",
                    automated = false,
                ),
            ),
        )

        val payload = server.callTool("daemonitor_current_processes", jsonObject())
        val commandLine = payload.array("processes")!!
            .values
            .filterIsInstance<JsonObject>()
            .single()
            .string("commandLine")!!

        assertTrue(commandLine.contains("-Psigning.password=***"), commandLine)
        assertTrue(commandLine.contains("-Dapi.token=***"), commandLine)
        assertTrue(!commandLine.contains(secret), commandLine)
        // Non-secret argv (paths, main class) remains visible after Redactor.
        assertTrue(commandLine.contains("GradleDaemon"), commandLine)
    }

    @Test
    fun `search history includes bazel details only on opt-in and enforces limit cap`() {
        val tmp = java.nio.file.Files.createTempDirectory("mcp-bazel-details")
        val db = WatcherDatabase.open(tmp.resolve("watcher.db"))
        db.use {
            it.insertBuild(
                build(id = "bazel-rich-1", startMs = 2000, pid = 42).copy(
                    tool = BuildTool.BAZEL,
                    inferredSource = Source.BEP,
                ),
            )
            it.insertBuild(build(id = "gradle-plain-1", startMs = 1000, pid = 9))
            val detailsQuery = BazelBuildDetailsQuery { ids ->
                if ("bazel-rich-1" in ids) {
                    mapOf(
                        "bazel-rich-1" to BazelBuildDetailsRecord(
                            buildId = "bazel-rich-1",
                            schemaVersion = 1L,
                            bazelVersion = "8.4.2",
                            sourceFormat = "json",
                            collectionState = "sealed",
                            updatedAtMs = 3000L,
                            metricsJson = """{"timing":{"wall_ms":4062},"actions":{"executed":6}}""",
                        ),
                    )
                } else {
                    emptyMap()
                }
            }
            val server = DaemonitorMcpServer(
                DefaultDaemonitorQueryService(
                    builds = it,
                    samples = it,
                    processSource = ProcessSource { emptyList() },
                    history = it,
                    bazelDetails = detailsQuery,
                ),
            )

            val defaultPayload = server.callTool("daemonitor_search_history", jsonObject())
            val defaultBuilds = defaultPayload.array("builds")!!.values.filterIsInstance<JsonObject>()
            assertTrue(defaultBuilds.all { it.obj("bazelDetails") == null })

            val optInPayload = server.callTool(
                "daemonitor_search_history",
                jsonObject("include_metrics" to JsonBoolean(true)),
            )
            val optInBuilds = optInPayload.array("builds")!!.values.filterIsInstance<JsonObject>()
            val bazelRow = optInBuilds.first { it.string("buildId") == "bazel-rich-1" }
            val gradleRow = optInBuilds.first { it.string("buildId") == "gradle-plain-1" }
            val details = bazelRow.obj("bazelDetails")!!
            assertEquals("8.4.2", details.string("bazelVersion"))
            assertEquals("sealed", details.string("collectionState"))
            assertEquals(4062L, details.obj("metrics")!!.obj("timing")!!.long("wall_ms"))
            assertEquals(null, gradleRow.obj("bazelDetails"))

            val errorResponse = server.request(
                "tools/call",
                jsonObject(
                    "name" to JsonString("daemonitor_search_history"),
                    "arguments" to jsonObject(
                        "include_metrics" to JsonBoolean(true),
                        "limit" to JsonNumber(25),
                    ),
                ),
            )
            assertEquals(-32602L, errorResponse.obj("error")!!.long("code"))
        }
    }

    private fun server(
        tmp: Path,
        currentProcesses: List<GradleProcess> = emptyList(),
    ): DaemonitorMcpServer =
        DaemonitorMcpServer(
            queryService(WatcherDatabase.open(tmp.resolve("watcher.db")), currentProcesses),
        )

    private fun queryService(
        database: WatcherDatabase,
        currentProcesses: List<GradleProcess>,
    ) = DefaultDaemonitorQueryService(
        builds = database,
        samples = database,
        processSource = ProcessSource { currentProcesses },
        history = database,
                    bazelDetails = database,
    )

    private fun DaemonitorMcpServer.request(method: String, params: JsonObject = jsonObject()): JsonObject =
        handle(
            jsonObject(
                "jsonrpc" to JsonString("2.0"),
                "id" to JsonNumber(1),
                "method" to JsonString(method),
                "params" to params,
            ),
        )!!

    private fun DaemonitorMcpServer.callTool(name: String, arguments: JsonObject): JsonObject {
        val response = request(
            "tools/call",
            jsonObject(
                "name" to JsonString(name),
                "arguments" to arguments,
            ),
        )
        val text = response.result()
            .array("content")!!
            .values
            .filterIsInstance<JsonObject>()
            .single()
            .string("text")!!
        return Json.parse(text) as JsonObject
    }

    private fun JsonObject.result(): JsonObject = obj("result")!!

    private fun build(
        id: String,
        startMs: Long,
        pid: Long = 1,
        project: String = "/repo",
        identity: String? = "uid-$pid",
        status: FinalStatus = FinalStatus.SUCCESS,
    ) = Build(
        buildId = id,
        daemonPid = pid,
        daemonIdentity = identity,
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
}

private typealias TempDirArg = org.junit.jupiter.api.io.TempDir
