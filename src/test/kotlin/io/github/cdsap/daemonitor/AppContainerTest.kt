package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.DaemonLogLine
import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.update.UpdateService
import io.github.cdsap.daemonitor.collect.DaemonLogWatcher
import io.github.cdsap.daemonitor.collect.ProcessCollector
import io.github.cdsap.daemonitor.distribution.DistributionChannel
import io.github.cdsap.daemonitor.domain.BuildAggregator
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonObject
import io.github.cdsap.daemonitor.mcp.DaemonitorMcpServer
import io.github.cdsap.daemonitor.persistence.RetentionRepository
import io.github.cdsap.daemonitor.persistence.Settings
import io.github.cdsap.daemonitor.store.SettingsStore
import io.github.cdsap.daemonitor.store.WatcherDatabase
import io.github.cdsap.daemonitor.update.UpdateCheckResult
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.io.TempDir
import java.nio.file.Path
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue
import kotlin.test.assertSame

class AppContainerTest {
    @Test
    fun `HTTP observation never opens the configured history database`(@TempDir tmp: Path) {
        val db = tmp.resolve("unopened").resolve("remote.db")
        val source = object : io.github.cdsap.daemonitor.application.BuildSource {
            override fun recentBuilds(limit: Int) = emptyList<io.github.cdsap.daemonitor.domain.model.Build>()
        }
        AppContainer(
            databasePath = db,
            settingsPath = tmp.resolve("settings.properties"),
            mode = io.github.cdsap.daemonitor.application.MonitoringMode.HttpReadOnly(source),
        ).use { container ->
            assertTrue(container.database.recent().isEmpty())
            assertTrue(!java.nio.file.Files.exists(db.parent))
        }
    }

    @Test
    fun `container exposes default monitoring ports`(@TempDir tmp: Path) {
        AppContainer(
            databasePath = tmp.resolve("watcher.db"),
            settingsPath = tmp.resolve("settings.properties"),
        ).use { container ->
            assertIs<ProcessCollector>(container.processSource)
            assertIs<DaemonLogWatcher>(container.daemonLogSource)
            assertIs<WatcherDatabase>(container.database)
            assertIs<RetentionRepository>(container.retentionRepository)
            assertIs<SettingsStore>(container.settingsStore)
            assertIs<BuildAggregator>(container.buildAggregator)
            assertIs<WatcherRuntime>(container.runtime)
            assertIs<UpdateService>(container.updateService)
            assertEquals(DistributionChannel.DIRECT, container.distributionChannel)

            assertIs<WatcherService>(container.createDesktopService())
            assertIs<DaemonitorMcpServer>(
                container.createMcpServer(currentProcessesProvider = { emptyList() }),
            )
        }
    }

    @Test
    fun `container exposes injected monitoring ports`(@TempDir tmp: Path) {
        val processSource = ProcessSource { emptyList() }
        val logSource = object : DaemonLogSource {
            override fun discover() = emptyList<DaemonLog>()

            override fun readNewLines(log: DaemonLog) = emptyList<DaemonLogLine>()

            override fun tailFor(log: DaemonLog) = emptyList<String>()
        }

        AppContainer(
            databasePath = tmp.resolve("watcher.db"),
            settingsPath = tmp.resolve("settings.properties"),
            processSource = processSource,
            logSource = logSource,
        ).use { container ->
            assertSame(processSource, container.processSource)
            assertSame(logSource, container.daemonLogSource)
        }
    }

    @Test
    fun `app store distribution disables GitHub updater`(@TempDir tmp: Path) = runTest {
        AppContainer(
            databasePath = tmp.resolve("watcher.db"),
            settingsPath = tmp.resolve("settings.properties"),
            distribution = DistributionChannel.APP_STORE,
        ).use { container ->
            assertEquals(DistributionChannel.APP_STORE, container.distributionChannel)
            assertEquals(UpdateCheckResult.ManagedByAppStore, container.updateService.check())
        }
    }

    @Test
    fun `container settings store uses configured path`(@TempDir tmp: Path) {
        val settingsPath = tmp.resolve("settings.properties")
        AppContainer(
            databasePath = tmp.resolve("watcher.db"),
            settingsPath = settingsPath,
        ).use { container ->
            container.settingsStore.save(Settings(retentionDays = 30))
            assertEquals(30L, SettingsStore(settingsPath).load().retentionDays)
        }
    }

    @Test
    fun `mcp stdio bootstrapper serves initialize from the shared database`(@TempDir tmp: Path) {
        val output = java.io.ByteArrayOutputStream()
        DaemonitorMcpStdio.run(
            database = WatcherDatabase.open(tmp.resolve("watcher.db")),
            processSource = ProcessSource { emptyList() },
            input = java.io.ByteArrayInputStream(
                """{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}
                """.trimIndent().toByteArray(),
            ),
            output = output,
        )
        val response = Json.parse(output.toString().substringAfter("\r\n\r\n")) as JsonObject
        assertEquals(1L, response.long("id"))
        assertIs<JsonObject>(response.obj("result"))
    }
}
