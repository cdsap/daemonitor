package io.github.cdsap.daemonitor.store

import app.cash.sqldelight.driver.jdbc.sqlite.JdbcSqliteDriver
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFails
import kotlin.test.assertFalse
import kotlin.test.assertNull

class SharedSchemaMigrationTest {
    @Test
    fun `shared upgrade fixtures preserve history availability and PID reuse across repeated opens`() {
        for (name in listOf("go-1.4.0", "kotlin-1.4.0", "partial", "legacy")) {
            val dir = Files.createTempDirectory("shared-upgrade")
            val path = dir.resolve("watcher.db")
            try {
                val sql = checkNotNull(javaClass.getResource("/compatibility/$name.sql")).readText()
                JdbcSqliteDriver("jdbc:sqlite:$path").use { driver ->
                    val connection = driver.getConnection()
                    try {
                        connection.createStatement().use { statement ->
                            sql.split(';').filter { it.isNotBlank() }.forEach { statement.execute(it) }
                        }
                    } finally { driver.closeConnection(connection) }
                }
                repeat(2) { pass ->
                    WatcherDatabase.open(path).use { database ->
                        val rows = database.processSamplesForPid(42)
                        assertEquals(2 + pass, rows.size, name)
                        val first = rows.single { it.startTimeMs == 1000L }
                        val reused = rows.single { it.startTimeMs == 3000L }
                        assertEquals(128L, first.rssMemoryMb, name)
                        assertEquals(2000L, first.timestampMs, name)
                        assertEquals(0.0, first.cpuPercent, name)
                        assertEquals(64L, reused.rssMemoryMb, name)
                        assertNull(reused.cpuPercent, name)
                        for (row in rows) {
                            assertEquals("java -Dtoken=*** GradleDaemon", row.commandLine, name)
                            assertFalse(row.heapAvailable, name)
                            assertNull(row.heapUsedMb, name)
                            assertNull(row.jit, name)
                            assertNull(row.classes, name)
                        }
                        val builds = database.recentBuilds()
                        assertEquals(if (name == "partial") 0 else 1, builds.size, name)
                        if (builds.isNotEmpty()) {
                            assertEquals("upgrade-build", builds.single().buildId, name)
                            assertEquals("IDE", builds.single().inferredSource.name, name)
                            assertEquals("-Ppassword=***", builds.single().logSnippet, name)
                        }
                        if (pass == 0) database.save(
                            GradleProcess(
                                pid = 42, parentPid = 1, type = ProcessType.GRADLE_DAEMON,
                                commandLine = "java -Dtoken=*** GradleDaemon",
                                workingDirectory = null, projectPath = null, cpuPercent = null,
                                rssMemoryMb = 32, maxHeapMb = null, minHeapMb = null, gc = null,
                                startTimeMs = 5000, status = "R",
                            ),
                            6000,
                        )
                    }
                }
            } finally { dir.toFile().deleteRecursively() }
        }
    }

    @Test
    fun `incompatible schema fails at open rather than producing a broken repository`() {
        val dir = Files.createTempDirectory("invalid-schema")
        val path = dir.resolve("watcher.db")
        try {
            JdbcSqliteDriver("jdbc:sqlite:$path").use { driver ->
                driver.execute(null, "CREATE TABLE process_samples (timestamp INTEGER)", 0)
                driver.closeConnection(driver.getConnection())
            }
            assertFails { WatcherDatabase.open(path).close() }
        } finally {
            dir.toFile().deleteRecursively()
        }
    }
}
