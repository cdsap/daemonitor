package io.github.cdsap.daemonitor.store

import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.BuildTool
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.Source
import io.github.cdsap.daemonitor.infrastructure.telemetry.BuildSessionSummaryParser
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import java.nio.file.Files
import java.sql.DriverManager
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class BuildSessionHistoryTest {
    @Test
    fun `persisted native rollup reaches all history readers without changing mixed builds`() = runTest {
        val directory = Files.createTempDirectory("session-history-")
        val path = directory.resolve("watcher.db")
        try {
            WatcherDatabase.open(path).use { db ->
                listOf("session-1" to BuildTool.XCODE, "old-xcode" to BuildTool.XCODE,
                    "gradle" to BuildTool.GRADLE, "bazel" to BuildTool.BAZEL).forEach { (id, tool) ->
                    db.save(Build(id, 42, null, null, null, "/app", 1000, 2000, 1.0,
                        null, null, null, Source.TERMINAL, FinalStatus.SUCCESS, null, tool = tool))
                }
                // Before cored has ever created its optional tables, legacy history still reads.
                assertEquals(4, db.recentBuilds().size)
                assertNull(db.recentBuilds().first { it.buildId == "session-1" }.sessionSummary)
            }
            DriverManager.getConnection("jdbc:sqlite:$path").use { connection ->
                connection.createStatement().use {
                    // Only the read surface is needed; Kotlin must neither create nor migrate this Go-owned table.
                    it.execute("CREATE TABLE build_observation_sessions(session_id TEXT PRIMARY KEY, ecosystem TEXT, summary_json TEXT)")
                }
                connection.prepareStatement("INSERT INTO build_observation_sessions VALUES (?, 'xcode', ?)").use {
                    for (id in listOf("session-1", "old-xcode", "gradle", "bazel")) {
                        it.setString(1, id)
                        it.setString(2, if (id == "old-xcode") null else summaryJson.replace("session-1", id))
                        it.executeUpdate()
                    }
                }
            }
            WatcherDatabase.open(path).use { db ->
                val builds = db.recentBuilds()
                val summary = builds.single { it.buildId == "session-1" }.sessionSummary!!
                assertEquals("session-1", summary.sessionId)
                // These are stored simultaneous peaks, deliberately smaller than 300 + 400.
                assertEquals(500L, summary.peakRssMb)
                assertEquals(9007199254740993L, summary.peakFootprintBytes)
                assertEquals(1.25, summary.cpuSeconds)
                assertEquals(2L, summary.maxParallelism)
                assertEquals(0L, summary.diskReadBytes)
                assertNull(summary.diskWriteBytes)
                assertEquals(listOf(100L, 200L), summary.processes.map { it.startTimeMs })
                assertEquals(listOf("confirmed", "ambiguous"), summary.processes.map { it.association })
                assertEquals(0L, summary.processes.first().diskReadBytes)
                assertNull(summary.processes.last().diskReadBytes)
                assertEquals(0L, summary.roles.single().diskReadBytes)
                assertNull(summary.roles.single().diskWriteBytes)
                assertEquals(summary, db.buildsFlow().first().single { it.buildId == "session-1" }.sessionSummary)
                assertEquals(summary, db.searchBuilds("session-1").single().sessionSummary)
                assertEquals(summary, db.buildsForDaemonPid(42).single { it.buildId == "session-1" }.sessionSummary)
                builds.filter { it.buildId != "session-1" }.forEach { assertNull(it.sessionSummary) }
            }
        } finally {
            directory.toFile().deleteRecursively()
        }
    }

    @Test
    fun `missing malformed future or mismatched summaries stay unavailable`() {
        for (json in listOf(null, "", "broken", "{}", summaryJson.replace("session-1", "another"),
            summaryJson.replace("daemonitor.observation.v1", "daemonitor.observation.v2"))) {
            assertNull(BuildSessionSummaryParser.parse(json, "session-1"))
        }
        val unsampled = BuildSessionSummaryParser.parse(
            """{"schema_version":"daemonitor.observation.v1","session_id":"s","processes":[],"total_peak_rss_mb":0}""", "s",
        )!!
        assertEquals(0L, unsampled.observedProcessCount)
        assertEquals(0L, unsampled.maxParallelism)
        assertNull(unsampled.cpuSeconds)
        val older = BuildSessionSummaryParser.parse(
            """{"schema_version":"daemonitor.observation.v1","session_id":"s","total_peak_rss_mb":10}""", "s",
        )!!
        assertNull(older.observedProcessCount)
        assertNull(older.maxParallelism)
        assertEquals(10L, older.peakRssMb)
    }

    private val summaryJson = """{
        "schema_version":"daemonitor.observation.v1","session_id":"session-1","ecosystem":"xcode",
        "observed_process_count":2,"max_parallelism":2,"total_peak_rss_mb":500,
        "total_peak_footprint_bytes":9007199254740993,"total_cpu_seconds":1.25,"total_disk_read_bytes":0,
        "concurrent_overlap":true,"unknown_future_field":true,
        "processes":[
          {"pid":42,"start_time_ms":100,"type":"XCODE_BUILD","association":"confirmed","sample_count":2,
           "peak_rss_mb":300,"cpu_seconds":0,"disk_read_bytes":0},
          {"pid":42,"start_time_ms":200,"type":"XCODE_BUILD_SERVICE","association":"ambiguous","sample_count":1,
           "peak_rss_mb":400,"disk_read_bytes":null}],
        "roles":[{"role":"XCODE_BUILD","observed_processes":1,"max_parallelism":1,"peak_rss_mb":300,
          "disk_read_bytes":0}]
    }"""
}
