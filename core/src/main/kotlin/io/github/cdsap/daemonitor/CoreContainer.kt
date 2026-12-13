package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.application.MonitoringMode
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.collect.DaemonLogWatcher
import io.github.cdsap.daemonitor.collect.ProcessCollector
import io.github.cdsap.daemonitor.config.MonitoringConfig
import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.domain.BuildAggregator
import io.github.cdsap.daemonitor.persistence.RetentionRepository
import io.github.cdsap.daemonitor.platform.AppDirectories
import io.github.cdsap.daemonitor.store.SettingsStore
import io.github.cdsap.daemonitor.store.WatcherDatabase
import java.nio.file.Path

/** Shared non-UI runtime wiring used by the desktop app and standalone CLI. */
class CoreContainer(
    databasePath: Path = AppDirectories.system.databasePath,
    settingsPath: Path = AppDirectories.system.settingsPath,
    private val clock: () -> Long = System::currentTimeMillis,
    ambientEnvNames: Set<String> = System.getenv().keys.toSet(),
    processSource: ProcessSource? = null,
    logSource: DaemonLogSource? = null,
    mode: MonitoringMode = MonitoringMode.Local,
    capabilities: CapabilityPolicy = CapabilityPolicy.current,
) : AutoCloseable {
    val processSource: ProcessSource = processSource ?: ProcessCollector(capabilities = capabilities)
    val daemonLogSource: DaemonLogSource = logSource ?: DaemonLogWatcher()
    val database = if (mode is MonitoringMode.HttpReadOnly) WatcherDatabase.inMemory() else WatcherDatabase.open(
        databasePath,
        filePrivacy = io.github.cdsap.daemonitor.infrastructure.files.LocalDatabaseFilePrivacy(capabilities = capabilities),
    )
    val retentionRepository: RetentionRepository = database
    val settingsStore = SettingsStore(settingsPath)
    val settingsService: SettingsService = SettingsService(settingsStore, retentionRepository, clock)
    val buildAggregator = BuildAggregator(
        sampleProvider = database,
        ambientEnvNames = ambientEnvNames,
        logSnippetLimit = with(MonitoringConfig.DEFAULT.logSnippetLimit) {
            BuildAggregator.LogSnippetLimit(lines = lines, chars = chars)
        },
    )
    val runtime = WatcherRuntime(
        processSource = this.processSource,
        logSource = this.daemonLogSource,
        aggregator = buildAggregator,
        builds = database,
        samples = database,
        mode = mode,
        retentionPolicy = RetentionPolicy.DEFAULT,
        retentionDays = { settingsStore.load().retentionDays },
        clock = clock,
        // PreferGo: cored writes builds into this shared DB; fingerprint changes drive History refresh.
        retainedBuilds = { database.recent() },
    )

    override fun close() {
        runCatching { (processSource as? AutoCloseable)?.close() }
        database.close()
    }
}
