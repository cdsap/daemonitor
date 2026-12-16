package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.application.DaemonBuildSource
import io.github.cdsap.daemonitor.application.DefaultDaemonitorQueryService
import io.github.cdsap.daemonitor.application.MonitoringMode
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.ProcessSampleQuery
import io.github.cdsap.daemonitor.application.update.UpdateService
import io.github.cdsap.daemonitor.config.MonitoringConfig
import io.github.cdsap.daemonitor.domain.BuildAggregator
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.distribution.DistributionChannel
import io.github.cdsap.daemonitor.infrastructure.update.updateServiceForDistribution
import io.github.cdsap.daemonitor.mcp.DaemonitorMcpServer
import io.github.cdsap.daemonitor.persistence.BuildRepository
import io.github.cdsap.daemonitor.persistence.RetentionRepository
import io.github.cdsap.daemonitor.platform.AppDirectories
import io.github.cdsap.daemonitor.store.SettingsStore
import io.github.cdsap.daemonitor.store.WatcherDatabase
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import java.nio.file.Path

/**
 * Application composition root. Delegates shared monitoring infrastructure to [CoreContainer]
 * and keeps desktop-specific services, distribution, and update wiring here so entry points
 * stay thin bootstrappers.
 */
class AppContainer(
    databasePath: Path = AppDirectories.system.databasePath,
    settingsPath: Path = AppDirectories.system.settingsPath,
    private val clock: () -> Long = System::currentTimeMillis,
    ambientEnvNames: Set<String> = System.getenv().keys.toSet(),
    distribution: DistributionChannel = BuildInfo.current.distribution,
    processSource: ProcessSource? = null,
    logSource: DaemonLogSource? = null,
    mode: MonitoringMode = MonitoringMode.Local,
    private val daemonBuildSource: DaemonBuildSource? = null,
) : AutoCloseable {
    private val sshAliases = io.github.cdsap.daemonitor.remote.SshAliasStore(settingsPath.resolveSibling("ssh-aliases.txt"))
    private val core = CoreContainer(
        databasePath = databasePath,
        settingsPath = settingsPath,
        clock = clock,
        ambientEnvNames = ambientEnvNames,
        processSource = processSource,
        logSource = logSource,
        mode = mode,
        capabilities = CapabilityPolicy(distribution),
    )

    val database: WatcherDatabase = core.database
    val retentionRepository: RetentionRepository = core.retentionRepository
    val settingsStore: SettingsStore = core.settingsStore
    val settingsService: SettingsService = core.settingsService
    val buildAggregator: BuildAggregator = core.buildAggregator
    val runtime: WatcherRuntime = core.runtime
    val processSource: ProcessSource = core.processSource
    val daemonLogSource: DaemonLogSource = core.daemonLogSource
    /** Live process source actually used by [runtime] (Go core or JVM collector). */
    val liveProcessSource: ProcessSource = this.processSource

    val distributionChannel: DistributionChannel = distribution
    val updateService: UpdateService = updateServiceForDistribution(distribution)

    fun createDesktopService(
        uiDispatcher: CoroutineDispatcher = Dispatchers.Main,
        ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
    ): WatcherService = WatcherService(
        capabilities = CapabilityPolicy(distributionChannel),
        runtime = runtime,
        hostContextSource = liveProcessSource as? io.github.cdsap.daemonitor.application.HostContextSource,
        historyService = HistoryService(database),
        settingsService = settingsService,
        mcpController = McpServiceController.create(::createMcpServer),
        updateService = updateService,
        monitoringService = MonitoringService(
            pollAction = { runtime.pollOnce() },
            ioDispatcher = ioDispatcher,
            pollInterval = MonitoringConfig.DEFAULT.pollInterval,
        ),
        uiDispatcher = uiDispatcher,
        clock = clock,
        daemonBuildSource = daemonBuildSource,
        processSampleRepository = database,
        hostDirectory = io.github.cdsap.daemonitor.remote.HostDirectory(sshAliases),
    )

    fun createMcpServer(
        currentProcessesProvider: () -> List<GradleProcess> = { liveProcessSource.currentProcesses() },
    ): DaemonitorMcpServer {
        val policy = CapabilityPolicy(distributionChannel)
        policy.requireAllowed(policy.localMcpHttp)
        val builds: BuildRepository = database
        val samples: ProcessSampleQuery = database
        return DaemonitorMcpServer(
            DefaultDaemonitorQueryService(
                builds = builds,
                samples = samples,
                processSource = ProcessSource { currentProcessesProvider() },
                history = database,
                    bazelDetails = database,
            ),
        )
    }

    override fun close() {
        core.close()
    }
}
