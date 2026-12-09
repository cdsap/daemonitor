package io.github.cdsap.daemonitor.store

import app.cash.sqldelight.driver.jdbc.sqlite.JdbcSqliteDriver
import app.cash.sqldelight.db.QueryResult
import app.cash.sqldelight.db.SqlDriver
import app.cash.sqldelight.db.SqlPreparedStatement
import io.github.cdsap.daemonitor.store.db.WatcherDb

internal object SharedSchemaMigrations {
    private val columnAddition = Regex("ALTER TABLE ([a-z_]+) ADD COLUMN ([a-z_]+) .*", RegexOption.IGNORE_CASE)
    private val tableCreation = Regex("CREATE TABLE ([a-z_]+)", RegexOption.IGNORE_CASE)

    /**
     * Add columns introduced after a DB was first created. SQLite has no ADD COLUMN IF NOT
     * EXISTS, so inspect columns before applying additive changes. Unexpected errors propagate.
     */
    fun migrate(driver: JdbcSqliteDriver) {
        createMissingSchema(driver, includeIndexes = false)
        migrateLegacyProcessLifecycleTables(driver)
        val knownColumns = mutableMapOf<String, MutableSet<String>>()
        listOf(
            "CREATE TABLE IF NOT EXISTS process_command_lines (id INTEGER PRIMARY KEY AUTOINCREMENT, command_line TEXT NOT NULL UNIQUE)",
            "ALTER TABLE process_samples ADD COLUMN command_line_id INTEGER",
            "CREATE INDEX IF NOT EXISTS process_samples_command_line ON process_samples(command_line_id)",
            "ALTER TABLE builds ADD COLUMN agent TEXT",
            "ALTER TABLE builds ADD COLUMN agent_provider TEXT",
            "ALTER TABLE builds ADD COLUMN tool TEXT NOT NULL DEFAULT 'GRADLE'",
            "ALTER TABLE builds ADD COLUMN bazel_profile TEXT",
            "ALTER TABLE builds ADD COLUMN window_summaries TEXT",
            "CREATE INDEX IF NOT EXISTS builds_tool ON builds(tool)",
            "CREATE TABLE IF NOT EXISTS bazel_build_details (build_id TEXT PRIMARY KEY NOT NULL REFERENCES builds(build_id) ON DELETE CASCADE, schema_version INTEGER NOT NULL CHECK (schema_version = 1), bazel_version TEXT, source_format TEXT NOT NULL CHECK (source_format IN ('json', 'binary')), collection_state TEXT NOT NULL CHECK (collection_state IN ('partial', 'sealed', 'truncated', 'invalid')), updated_at_ms INTEGER NOT NULL, metrics_json TEXT NOT NULL CHECK (length(CAST(metrics_json AS BLOB)) <= 1048576))",
            "ALTER TABLE process_samples ADD COLUMN jit_present INTEGER",
            "ALTER TABLE process_samples ADD COLUMN jit_compiled_count INTEGER",
            "ALTER TABLE process_samples ADD COLUMN jit_failed_count INTEGER",
            "ALTER TABLE process_samples ADD COLUMN jit_invalid_count INTEGER",
            "ALTER TABLE process_samples ADD COLUMN jit_compilation_time_seconds REAL",
            "ALTER TABLE process_samples ADD COLUMN classes_present INTEGER",
            "ALTER TABLE process_samples ADD COLUMN classes_loaded INTEGER",
            "ALTER TABLE process_samples ADD COLUMN classes_unloaded_total INTEGER",
            "ALTER TABLE process_samples ADD COLUMN classes_loaded_total INTEGER",
            "ALTER TABLE process_samples ADD COLUMN classes_time_seconds REAL",
            "ALTER TABLE process_samples ADD COLUMN young_gc_time_seconds REAL",
            "ALTER TABLE process_samples ADD COLUMN full_gc_time_seconds REAL",
            "ALTER TABLE process_samples ADD COLUMN concurrent_gc_time_seconds REAL",
            "ALTER TABLE process_samples ADD COLUMN total_gc_time_seconds REAL",
            "ALTER TABLE process_samples ADD COLUMN start_time_ms INTEGER NOT NULL DEFAULT 0",
            "ALTER TABLE process_samples ADD COLUMN heap_used_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN heap_committed_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN heap_max_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN heap_sampled_at_ms INTEGER",
            "ALTER TABLE process_samples ADD COLUMN heap_available INTEGER",
            "ALTER TABLE process_samples ADD COLUMN virtual_memory_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN swap_memory_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN thread_count INTEGER",
            "ALTER TABLE process_samples ADD COLUMN read_bytes INTEGER",
            "ALTER TABLE process_samples ADD COLUMN write_bytes INTEGER",
            "ALTER TABLE process_samples ADD COLUMN disk_read_bytes INTEGER",
            "ALTER TABLE process_samples ADD COLUMN disk_write_bytes INTEGER",
            "ALTER TABLE process_samples ADD COLUMN physical_footprint_bytes INTEGER",
            "ALTER TABLE process_samples ADD COLUMN read_operations INTEGER",
            "ALTER TABLE process_samples ADD COLUMN write_operations INTEGER",
            "ALTER TABLE process_samples ADD COLUMN minor_page_faults INTEGER",
            "ALTER TABLE process_samples ADD COLUMN major_page_faults INTEGER",
            "ALTER TABLE process_samples ADD COLUMN voluntary_context_switches INTEGER",
            "ALTER TABLE process_samples ADD COLUMN involuntary_context_switches INTEGER",
            "ALTER TABLE process_samples ADD COLUMN open_file_descriptors INTEGER",
            "ALTER TABLE process_samples ADD COLUMN metaspace_used_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN metaspace_committed_mb INTEGER",
            "ALTER TABLE process_samples ADD COLUMN young_gc_count INTEGER",
            "ALTER TABLE process_samples ADD COLUMN young_gc_time_ms INTEGER",
            "ALTER TABLE process_samples ADD COLUMN old_gc_count INTEGER",
            "ALTER TABLE process_samples ADD COLUMN old_gc_time_ms INTEGER",
            "ALTER TABLE process_samples ADD COLUMN java_version TEXT",
            "ALTER TABLE process_samples ADD COLUMN java_vendor TEXT",
            "ALTER TABLE process_samples ADD COLUMN active_processor_count INTEGER",
            "CREATE INDEX IF NOT EXISTS process_samples_ts ON process_samples(timestamp)",
            "CREATE TABLE IF NOT EXISTS process_instances (id TEXT PRIMARY KEY NOT NULL, host_id TEXT NOT NULL DEFAULT '', pid INTEGER NOT NULL, create_time_ms INTEGER NOT NULL, process_type TEXT NOT NULL, name TEXT, command_line TEXT NOT NULL DEFAULT '', first_observed_ms INTEGER NOT NULL, last_observed_ms INTEGER NOT NULL, disappeared_at_ms INTEGER, UNIQUE(host_id, pid, create_time_ms))",
            "CREATE INDEX IF NOT EXISTS process_instances_pid ON process_instances(pid)",
            "CREATE INDEX IF NOT EXISTS process_instances_last_obs ON process_instances(last_observed_ms)",
            "CREATE INDEX IF NOT EXISTS process_instances_alive ON process_instances(disappeared_at_ms)",
            "CREATE TABLE IF NOT EXISTS metric_definitions (metric_id TEXT PRIMARY KEY, name TEXT NOT NULL, unit TEXT, kind TEXT NOT NULL, temporality TEXT NOT NULL, source TEXT NOT NULL, platform TEXT, UNIQUE(name, source, platform))",
            "CREATE TABLE IF NOT EXISTS resource_scopes (scope_id TEXT PRIMARY KEY, scope_type TEXT NOT NULL, identity TEXT NOT NULL, metadata_json TEXT, first_observed_at INTEGER NOT NULL, last_observed_at INTEGER NOT NULL, UNIQUE(scope_type, identity))",
            "CREATE TABLE IF NOT EXISTS metric_samples (sample_id INTEGER PRIMARY KEY AUTOINCREMENT, timestamp INTEGER NOT NULL, instance_id TEXT NOT NULL REFERENCES process_instances(id), scope_id TEXT REFERENCES resource_scopes(scope_id), metric_id TEXT NOT NULL REFERENCES metric_definitions(metric_id), int_value INTEGER, real_value REAL, source TEXT NOT NULL, sampled_at INTEGER NOT NULL, CHECK ((int_value IS NOT NULL AND real_value IS NULL) OR (int_value IS NULL AND real_value IS NOT NULL)))",
            "CREATE INDEX IF NOT EXISTS metric_samples_instance_metric_ts ON metric_samples(instance_id, metric_id, timestamp)",
            "CREATE INDEX IF NOT EXISTS metric_samples_metric_ts ON metric_samples(metric_id, timestamp)",
            "CREATE TABLE IF NOT EXISTS process_events (id INTEGER PRIMARY KEY AUTOINCREMENT, schema_version INTEGER NOT NULL DEFAULT 1, event_type TEXT NOT NULL, timestamp_ms INTEGER NOT NULL, process_instance_id TEXT NOT NULL, pid INTEGER NOT NULL, process_type TEXT, source TEXT NOT NULL DEFAULT 'process_poll', metadata_json TEXT)",
            "CREATE INDEX IF NOT EXISTS process_events_ts ON process_events(timestamp_ms)",
            "CREATE INDEX IF NOT EXISTS process_events_instance_ts ON process_events(process_instance_id, timestamp_ms)",
            "CREATE TABLE IF NOT EXISTS collection_capabilities (capability_id TEXT PRIMARY KEY, name TEXT NOT NULL, source TEXT NOT NULL, supported INTEGER NOT NULL, available INTEGER NOT NULL, details_json TEXT, updated_at INTEGER NOT NULL)",
            "CREATE TABLE IF NOT EXISTS observation_sessions (name TEXT PRIMARY KEY NOT NULL, host_id TEXT NOT NULL, association TEXT NOT NULL, opened_at_ms INTEGER NOT NULL, closed_at_ms INTEGER, response_json TEXT)",
            "CREATE TABLE IF NOT EXISTS observation_session_processes (session_name TEXT NOT NULL, host_id TEXT NOT NULL, pid INTEGER NOT NULL, start_time_ms INTEGER NOT NULL, process_type TEXT NOT NULL DEFAULT '', PRIMARY KEY(session_name, host_id, pid, start_time_ms), FOREIGN KEY(session_name) REFERENCES observation_sessions(name))",
            "CREATE TABLE IF NOT EXISTS observation_session_process_summaries (session_name TEXT NOT NULL, host_id TEXT NOT NULL, pid INTEGER NOT NULL, start_time_ms INTEGER NOT NULL, process_type TEXT NOT NULL DEFAULT '', sample_count INTEGER NOT NULL, first_rss_mb INTEGER NOT NULL, peak_rss_mb INTEGER NOT NULL, last_rss_mb INTEGER NOT NULL, delta_rss_mb INTEGER NOT NULL, association TEXT NOT NULL, PRIMARY KEY(session_name, host_id, pid, start_time_ms), FOREIGN KEY(session_name) REFERENCES observation_sessions(name))",
            "CREATE INDEX IF NOT EXISTS observation_sessions_opened ON observation_sessions(opened_at_ms)",
            "ALTER TABLE observation_session_processes ADD COLUMN process_type TEXT NOT NULL DEFAULT ''",
            "ALTER TABLE observation_session_process_summaries ADD COLUMN process_type TEXT NOT NULL DEFAULT ''",
        ).forEach { sql ->
            val addition = columnAddition.matchEntire(sql)
            val columns = addition?.let {
                knownColumns.getOrPut(it.groupValues[1]) { tableColumns(driver, it.groupValues[1]).toMutableSet() }
            }
            if (addition == null || addition.groupValues[2] !in columns.orEmpty()) {
                try {
                    driver.execute(null, sql, 0)
                    addition?.let { columns?.add(it.groupValues[2]) }
                } catch (error: Exception) {
                    throw IllegalStateException("Failed shared database migration: $sql", error)
                }
            }
        }
        val required = mapOf(
            "process_samples" to setOf("id", "timestamp", "pid", "parent_pid", "process_type", "command_line", "rss_memory_mb", "status"),
            "builds" to setOf("build_id", "daemon_pid", "start_time", "final_status"),
        )
        required.forEach { (table, columns) ->
            check(tableColumns(driver, table).containsAll(columns)) { "Incompatible shared database table: $table" }
        }
        createMissingSchema(driver, includeIndexes = true)
    }

    private fun createMissingSchema(driver: JdbcSqliteDriver, includeIndexes: Boolean) {
        // Reuse SQLDelight's canonical CREATE statements for tables absent from a partial
        // shared database. Existing tables are upgraded below, never replaced.
        WatcherDb.Schema.create(object : SqlDriver by driver {
            override fun execute(
                identifier: Int?,
                sql: String,
                parameters: Int,
                binders: (SqlPreparedStatement.() -> Unit)?,
            ): QueryResult<Long> {
                val table = tableCreation.find(sql)?.groupValues?.get(1)
                if (table != null && tableColumns(driver, table).isNotEmpty()) return QueryResult.Value(0L)
                if (sql.trimStart().startsWith("CREATE INDEX", ignoreCase = true)) {
                    if (!includeIndexes) return QueryResult.Value(0L)
                    return driver.execute(identifier, sql.replaceFirst("CREATE INDEX", "CREATE INDEX IF NOT EXISTS"), parameters, binders)
                }
                return driver.execute(identifier, sql, parameters, binders)
            }
        })
    }

    /**
     * Pre-#484 Kotlin created process_instances/process_events with different column names than
     * cored. CREATE IF NOT EXISTS cannot rename them; rebuild once when the legacy shape is found.
     */
    private fun migrateLegacyProcessLifecycleTables(driver: JdbcSqliteDriver) {
        val instanceCols = tableColumns(driver, "process_instances")
        val eventCols = tableColumns(driver, "process_events")
        val needsInstances = instanceCols.isNotEmpty() &&
            "instance_id" in instanceCols && "id" !in instanceCols
        val needsEvents = eventCols.isNotEmpty() &&
            "timestamp" in eventCols && "timestamp_ms" !in eventCols
        if (!needsInstances && !needsEvents) return

        driver.execute(null, "PRAGMA foreign_keys = OFF", 0)
        try {
            if (needsEvents) {
                driver.execute(
                    null,
                    """
                    CREATE TABLE process_events_cored (
                      id INTEGER PRIMARY KEY AUTOINCREMENT,
                      schema_version INTEGER NOT NULL DEFAULT 1,
                      event_type TEXT NOT NULL,
                      timestamp_ms INTEGER NOT NULL,
                      process_instance_id TEXT NOT NULL,
                      pid INTEGER NOT NULL,
                      process_type TEXT,
                      source TEXT NOT NULL DEFAULT 'process_poll',
                      metadata_json TEXT
                    )
                    """.trimIndent(),
                    0,
                )
                driver.execute(
                    null,
                    """
                    INSERT INTO process_events_cored(
                      event_type, timestamp_ms, process_instance_id, pid, process_type, source, metadata_json
                    )
                    SELECT event_type, timestamp, instance_id,
                      CAST(
                        CASE
                          WHEN instr(instance_id, ':') > 0
                          THEN substr(instance_id, 1, instr(instance_id, ':') - 1)
                          ELSE '0'
                        END AS INTEGER
                      ),
                      NULL, source, metadata_json
                    FROM process_events
                    """.trimIndent(),
                    0,
                )
                driver.execute(null, "DROP TABLE process_events", 0)
                driver.execute(null, "ALTER TABLE process_events_cored RENAME TO process_events", 0)
                driver.execute(null, "CREATE INDEX IF NOT EXISTS process_events_ts ON process_events(timestamp_ms)", 0)
                driver.execute(
                    null,
                    "CREATE INDEX IF NOT EXISTS process_events_instance_ts ON process_events(process_instance_id, timestamp_ms)",
                    0,
                )
            }

            if (needsInstances) {
                driver.execute(
                    null,
                    """
                    CREATE TABLE process_instances_cored (
                      id TEXT PRIMARY KEY NOT NULL,
                      host_id TEXT NOT NULL DEFAULT '',
                      pid INTEGER NOT NULL,
                      create_time_ms INTEGER NOT NULL,
                      process_type TEXT NOT NULL,
                      name TEXT,
                      command_line TEXT NOT NULL DEFAULT '',
                      first_observed_ms INTEGER NOT NULL,
                      last_observed_ms INTEGER NOT NULL,
                      disappeared_at_ms INTEGER,
                      UNIQUE(host_id, pid, create_time_ms)
                    )
                    """.trimIndent(),
                    0,
                )
                driver.execute(
                    null,
                    """
                    INSERT INTO process_instances_cored(
                      id, host_id, pid, create_time_ms, process_type, name, command_line,
                      first_observed_ms, last_observed_ms, disappeared_at_ms
                    )
                    SELECT instance_id, '', pid, first_observed_at, process_type, NULL,
                      COALESCE(config_json, ''), first_observed_at, last_observed_at, NULL
                    FROM process_instances
                    """.trimIndent(),
                    0,
                )
                driver.execute(null, "DROP TABLE process_instances", 0)
                driver.execute(null, "ALTER TABLE process_instances_cored RENAME TO process_instances", 0)
                driver.execute(null, "CREATE INDEX IF NOT EXISTS process_instances_pid ON process_instances(pid)", 0)
                driver.execute(
                    null,
                    "CREATE INDEX IF NOT EXISTS process_instances_last_obs ON process_instances(last_observed_ms)",
                    0,
                )
                driver.execute(
                    null,
                    "CREATE INDEX IF NOT EXISTS process_instances_alive ON process_instances(disappeared_at_ms)",
                    0,
                )
            }
        } finally {
            driver.execute(null, "PRAGMA foreign_keys = ON", 0)
        }
    }

    private fun tableColumns(driver: JdbcSqliteDriver, table: String): Set<String> {
        val connection = driver.getConnection()
        try {
            return connection.createStatement().use { statement ->
                statement.executeQuery("PRAGMA table_info($table)").use { resultSet ->
                    buildSet {
                        while (resultSet.next()) {
                            add(resultSet.getString("name"))
                        }
                    }
                }
            }
        } finally {
            driver.closeConnection(connection)
        }
    }

}
