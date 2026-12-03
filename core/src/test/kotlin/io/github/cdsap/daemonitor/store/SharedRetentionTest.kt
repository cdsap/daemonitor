package io.github.cdsap.daemonitor.store

import app.cash.sqldelight.driver.jdbc.sqlite.JdbcSqliteDriver
import java.nio.file.Files
import java.nio.file.Path
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFails

class SharedRetentionTest {
    @Test
    fun `retention purges both session schemas and keeps active windows`() = fixture { path, database ->
        database.purgeOlderThan(nowMs = 200_000_000, retentionDays = 1)
        JdbcSqliteDriver("jdbc:sqlite:$path").use { driver ->
            assertEquals(1, count(driver, "observation_sessions"))
            assertEquals(1, count(driver, "observation_session_processes"))
            assertEquals(1, count(driver, "build_observation_sessions"))
            assertEquals(1, count(driver, "build_session_process_links"))
        }
    }

    @Test
    fun `failed session purge rolls back sample deletion`() = fixture { path, database ->
        JdbcSqliteDriver("jdbc:sqlite:$path").use { driver ->
            driver.execute(null, "CREATE TRIGGER fail_retention BEFORE DELETE ON observation_sessions BEGIN SELECT RAISE(ABORT, 'injected failure'); END", 0)
            driver.execute(null, "INSERT INTO process_samples(timestamp,pid,parent_pid,process_type,command_line,rss_memory_mb,start_time_ms,status) VALUES(1,42,0,'GRADLE_DAEMON','java',1,1,'R')", 0)
        }
        assertFails { database.purgeOlderThan(nowMs = 200_000_000, retentionDays = 1) }
        JdbcSqliteDriver("jdbc:sqlite:$path").use { driver -> assertEquals(1, count(driver, "process_samples")) }
    }

    private fun fixture(block: (Path, WatcherDatabase) -> Unit) {
        val directory = Files.createTempDirectory("shared-retention")
        val path = directory.resolve("watcher.db")
        try {
            WatcherDatabase.open(path).use { database ->
                JdbcSqliteDriver("jdbc:sqlite:$path").use { driver ->
                    driver.execute(null, "CREATE TABLE build_observation_sessions(session_id TEXT PRIMARY KEY, ended_at_ms INTEGER)", 0)
                    driver.execute(null, "CREATE TABLE build_session_process_links(session_id TEXT)", 0)
                    for (name in listOf("old", "active")) {
                        val end = if (name == "old") "2" else "NULL"
                        driver.execute(null, "INSERT INTO build_observation_sessions VALUES('$name', $end)", 0)
                        driver.execute(null, "INSERT INTO build_session_process_links VALUES('$name')", 0)
                        driver.execute(null, "INSERT INTO observation_sessions(name,host_id,association,opened_at_ms,closed_at_ms) VALUES('$name','host','confirmed',1,$end)", 0)
                        driver.execute(null, "INSERT INTO observation_session_processes VALUES('$name','host',42,1,'GRADLE_DAEMON')", 0)
                    }
                }
                block(path, database)
            }
        } finally { directory.toFile().deleteRecursively() }
    }

    private fun count(driver: JdbcSqliteDriver, table: String): Int {
        val connection = driver.getConnection()
        try {
            return connection.createStatement().use { statement ->
                statement.executeQuery("SELECT COUNT(*) FROM $table").use { result -> result.next(); result.getInt(1) }
            }
        } finally { driver.closeConnection(connection) }
    }
}
