package io.github.cdsap.daemonitor.store

import app.cash.sqldelight.driver.jdbc.sqlite.JdbcSqliteDriver
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertFails

class SharedSchemaMigrationTest {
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
