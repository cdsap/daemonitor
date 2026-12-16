package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.application.DaemonBuildSource
import io.github.cdsap.daemonitor.application.isStrictSshFailure
import io.github.cdsap.daemonitor.coreipc.RemoteHealthSession
import io.github.cdsap.daemonitor.coreipc.parseGoCoreProcesses
import io.github.cdsap.daemonitor.coreipc.remoteCoreNowMs
import io.github.cdsap.daemonitor.coreipc.remoteDiagnostics
import io.github.cdsap.daemonitor.coreipc.remoteLifecycle
import io.github.cdsap.daemonitor.remote.FrameExchange
import io.github.cdsap.daemonitor.remote.HostDirectory
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.SshAliasStore
import io.github.cdsap.daemonitor.remote.SshFrames
import io.github.cdsap.daemonitor.application.DaemonLogTailResult
import io.github.cdsap.daemonitor.application.DiagnosticReport
import io.github.cdsap.daemonitor.application.LifecycleReport
import io.github.cdsap.daemonitor.application.HostContextSource
import io.github.cdsap.daemonitor.application.ObservationConnection
import io.github.cdsap.daemonitor.application.PollMonitoring
import io.github.cdsap.daemonitor.application.update.UpdateService
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.persistence.BuildRepository
import io.github.cdsap.daemonitor.persistence.RetentionRepository
import io.github.cdsap.daemonitor.persistence.RetainedProcessSampleRepository
import io.github.cdsap.daemonitor.persistence.SettingsRepository
import io.github.cdsap.daemonitor.store.SettingsStore
import io.github.cdsap.daemonitor.ui.history.HistoryViewModel
import io.github.cdsap.daemonitor.ui.live.ContextState
import io.github.cdsap.daemonitor.ui.live.DetailState
import io.github.cdsap.daemonitor.ui.live.LiveViewModel
import io.github.cdsap.daemonitor.ui.live.VisualTimeRange
import io.github.cdsap.daemonitor.ui.live.VisualTimelineViewModel
import io.github.cdsap.daemonitor.ui.settings.McpUiState
import io.github.cdsap.daemonitor.ui.settings.SettingsUiState
import io.github.cdsap.daemonitor.ui.settings.SettingsViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext

/**
 * Thin desktop facade that composes focused application services and projects results into
 * ViewModels. Prefer the extracted services for new call sites.
 */
class WatcherService(
    private val runtime: WatcherRuntime,
    val capabilities: CapabilityPolicy = CapabilityPolicy.current,
    private val hostContextSource: HostContextSource? = null,
    private val historyService: HistoryService,
    private val settingsService: SettingsService,
    private val mcpController: McpServiceController,
    private val updateService: UpdateService,
    private val monitoringService: MonitoringService,
    private val uiDispatcher: CoroutineDispatcher = Dispatchers.Main,
    private val clock: () -> Long = System::currentTimeMillis,
    private val daemonBuildSource: DaemonBuildSource? = null,
    private val processSampleRepository: RetainedProcessSampleRepository? = null,
    val hostDirectory: HostDirectory = HostDirectory(SshAliasStore()),
    private val remoteFrames: (String) -> FrameExchange = { alias -> SshFrames(alias) },
) {
    private var remoteJob: Job? = null
    @Volatile private var remoteExchange: FrameExchange? = null
    @Volatile private var remoteSession: RemoteHealthSession? = null
    private val connection get() = hostContextSource as? ObservationConnection

    /** Reject all publications from an invalidated connection, including already queued results. */
    private fun acceptConnection(): Boolean {
        if (connection?.isCurrent != false) return true
        liveViewModel.onConnectionInvalidated()
        visualTimelineViewModel.selectRange(VisualTimeRange.LIVE)
        historyViewModel.onBuilds(emptyList())
        historyViewModel.onProjects(emptyList())
        return false
    }

    val liveViewModel = LiveViewModel()
    val visualTimelineViewModel = VisualTimelineViewModel()
    val historyViewModel = HistoryViewModel()

    private val initialSettings = settingsService.load()

    val settingsViewModel = SettingsViewModel(
        initial = SettingsUiState(
            retentionDays = initialSettings.retentionDays,
            appearance = initialSettings.appearance,
            mcpEnabled = initialSettings.mcpEnabled && capabilities.localMcpHttp,
            mcpAvailable = capabilities.localMcpHttp,
            mcpPort = initialSettings.mcpPort,
            mcpToken = initialSettings.mcpToken,
        ),
        onRetentionChange = ::onRetentionChanged,
        onAppearanceChange = settingsService::updateAppearance,
        onMcpEnabledChange = ::onMcpEnabledChanged,
        updateService = updateService,
        scope = CoroutineScope(SupervisorJob() + uiDispatcher),
    )

    fun start(scope: CoroutineScope) {
        settingsViewModel.checkForUpdates()
        settingsService.purgeNow()
        monitoringService.start(scope) { pollSafely() }
        if (settingsViewModel.state.value.mcpEnabled) startMcpServer()
        monitoringService.launchIo { refreshHistory() }
    }

    /**
     * Stops MCP and cancels background poll/history work, waiting for it to finish.
     * Call this before closing the database so temp-dir cleanup cannot race in-flight SQLite access.
     */
    suspend fun stop() {
        remoteJob?.cancel()
        remoteExchange?.close()
        remoteExchange = null
        mcpController.stop()
        settingsViewModel.close()
        monitoringService.stop()
    }

    private fun onRetentionChanged(days: Long) {
        settingsService.updateRetention(days)
        monitoringService.launchIo { refreshHistory() }
    }

    private fun onMcpEnabledChanged(enabled: Boolean) {
        settingsService.updateMcpEnabled(enabled)
        if (monitoringService.boundScope == null) return
        if (enabled) {
            startMcpServer()
        } else {
            mcpController.stop()
            settingsViewModel.setMcpRunningState(McpUiState.Stopped)
        }
    }

    private fun startMcpServer() {
        val existing = mcpController.endpoint
        if (existing != null) {
            settingsViewModel.setMcpRunning(existing)
            return
        }
        monitoringService.launchIo {
            withContext(uiDispatcher) {
                settingsViewModel.setMcpRunningState(McpUiState.Starting)
            }
            val state = settingsViewModel.state.value
            mcpController.start(port = state.mcpPort, token = state.mcpToken)
                .onSuccess { endpoint ->
                    if (!settingsViewModel.state.value.mcpEnabled) {
                        mcpController.stop()
                        return@onSuccess
                    }
                    withContext(uiDispatcher) {
                        settingsViewModel.setMcpRunning(endpoint)
                    }
                }
                .onFailure { error ->
                    withContext(uiDispatcher) {
                        settingsViewModel.setMcpFailed(
                            error.message ?: error::class.simpleName ?: "Could not start MCP",
                        )
                    }
                }
        }
    }

    private suspend fun refreshHistory() {
        val builds = historyService.history()
        val projects = historyService.projects()
        withContext(uiDispatcher) {
            if (!acceptConnection()) return@withContext
            historyViewModel.onBuilds(builds)
            historyViewModel.onProjects(projects)
        }
    }

    suspend fun pollOnce() {
        if (hostDirectory.state.value.target is HostTarget.Remote) return
        val result = monitoringService.poll()
        val selectedTail = selectedDaemonTail(result)
        withContext(uiDispatcher) {
            if (!acceptConnection()) return@withContext
            liveViewModel.onPoll(result.processes, selectedTail, result.daemonLogs)
        }
        if (result.buildsChanged) {
            refreshHistory()
            refreshSelectedRecentBuilds()
        }
    }

    internal suspend fun pollSafely() {
        monitoringService.pollSafely(
            onResult = result@{ result ->
                if (hostDirectory.state.value.target is HostTarget.Remote) return@result
                val selectedTail = selectedDaemonTail(result)
                withContext(uiDispatcher) {
                    if (!acceptConnection()) return@withContext
                    liveViewModel.onPoll(result.processes, selectedTail, result.daemonLogs)
                }
                if (result.buildsChanged) {
                    refreshHistory()
                    refreshSelectedRecentBuilds()
                }
            },
            onFailure = { error ->
                val errorType = error::class.simpleName ?: "UnknownError"
                withContext(uiDispatcher) {
                    acceptConnection()
                    liveViewModel.onPollFailure(clock(), errorType)
                }
            },
        )
    }

    fun addSshAlias(raw: String) {
        capabilities.requireAllowed(capabilities.ssh)
        hostDirectory.addAlias(raw)
    }

    fun removeSshAlias(alias: String) {
        if (hostDirectory.removeAlias(alias) && hostDirectory.state.value.target == HostTarget.Remote(alias)) {
            selectHost(HostTarget.ThisMachine)
        }
    }

    fun selectHost(target: HostTarget) {
        if (target is HostTarget.Remote) capabilities.requireAllowed(capabilities.ssh)
        val generation = hostDirectory.select(target)
        val previous = remoteExchange
        remoteJob?.cancel()
        remoteJob = null
        remoteExchange = null
        previous?.close()
        liveViewModel.onConnectionInvalidated()
        val alias = (target as? HostTarget.Remote)?.alias ?: return
        remoteJob = monitoringService.launchIo {
            val frames = try {
                remoteFrames(alias)
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                withContext(uiDispatcher) { hostDirectory.fail(generation, error.message ?: "ssh failed", retry = false) }
                return@launchIo
            }
            remoteExchange = frames
            val remoteHealth = RemoteHealthSession(BuildInfo.current.version)
            remoteSession = remoteHealth
            try {
                var ready = false
                while (isActive && hostDirectory.state.value.generation == generation) {
                    try {
                        val rejected = remoteHealth.accept(frames.get("/v1/health"))
                        if (rejected != null) {
                            withContext(uiDispatcher) {
                                liveViewModel.onConnectionInvalidated()
                                hostDirectory.fail(generation, rejected, retry = false)
                            }
                            break
                        }
                        val processes = parseGoCoreProcesses(frames.get("/v1/processes"))
                        ready = true
                        withContext(uiDispatcher) {
                            if (hostDirectory.accept(generation)) liveViewModel.onPoll(processes)
                        }
                    } catch (error: CancellationException) {
                        throw error
                    } catch (error: Exception) {
                        val message = error.message ?: "ssh failed"
                        val retry = ready && !isStrictSshFailure(message) && message != SshFrames.TIMED_OUT
                        withContext(uiDispatcher) { hostDirectory.fail(generation, message, retry) }
                        if (!retry) break
                    }
                    delay(2_000)
                }
            } finally {
                if (remoteSession === remoteHealth) remoteSession = null
                if (remoteExchange === frames) remoteExchange = null
                frames.close()
            }
        }
    }

    fun select(pid: Long) {
        if (!acceptConnection()) return
        if (hostDirectory.state.value.target is HostTarget.Remote) {
            val generation = liveViewModel.select(pid, contextAvailable = false, includeLocalResources = false) ?: return
            val frames = remoteExchange ?: return
            val session = remoteSession
            val hostGeneration = hostDirectory.state.value.generation
            val process = (liveViewModel.state.value.detail as? DetailState.Selected)?.process?.takeIf { it.pid == pid } ?: return
            val read = checkedRemoteRead(frames, session)
            monitoringService.launchIo {
                try {
                    val until = remoteCoreNowMs(read).takeIf { it > 0 } ?: clock()
                    val since = until - 30 * 60 * 1000
                    val result = if (process.startTimeMs <= 0) {
                        ContextState.Unavailable
                    } else {
                        when (val report = remoteLifecycle(read, process.pid, process.startTimeMs, since, until)) {
                            LifecycleReport.Unavailable -> ContextState.Unavailable
                            is LifecycleReport.Ready -> ContextState.Loaded(report.snapshot)
                        }
                    }
                    withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onLifecycle(generation, result) }
                } catch (rejected: RemoteCoreRejected) {
                    rejectRemoteDetail(hostGeneration, rejected.reason)
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onLifecycle(generation, ContextState.Error) }
                }
            }
            monitoringService.launchIo {
                try {
                    val until = remoteCoreNowMs(read).takeIf { it > 0 } ?: clock()
                    val since = until - 30 * 60 * 1000
                    val result = if (process.startTimeMs <= 0) {
                        ContextState.Unavailable
                    } else {
                        when (val report = remoteDiagnostics(read, process.pid, process.startTimeMs, since, until)) {
                            DiagnosticReport.Unavailable -> ContextState.Unavailable
                            is DiagnosticReport.Ready -> ContextState.Loaded(report.rules)
                        }
                    }
                    withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onDiagnostics(generation, result) }
                } catch (rejected: RemoteCoreRejected) {
                    rejectRemoteDetail(hostGeneration, rejected.reason)
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onDiagnostics(generation, ContextState.Error) }
                }
            }
            return
        }
        val source = hostContextSource
        val generation = liveViewModel.select(pid, source != null) ?: return
        val process = (liveViewModel.state.value.detail as? DetailState.Selected)?.process?.takeIf { it.pid == pid } ?: return
        // Read the same snapshot that supplied the selected process's displayed log metadata.
        val selectedLog = liveViewModel.state.value.daemonLog
        if (source != null) {
            monitoringService.launchIo {
                val result = try { ContextState.Loaded(source.capabilities()) } catch (e: CancellationException) { throw e } catch (_: Exception) { ContextState.Error }
                withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onCapabilities(generation, result) }
            }
            monitoringService.launchIo {
                val until = clock()
                val since = until - 30 * 60 * 1000
                val result = try {
                    if (process.startTimeMs <= 0) {
                        ContextState.Unavailable
                    } else {
                        when (val report = source.diagnostics(process.pid, process.startTimeMs, since, until)) {
                            DiagnosticReport.Unavailable -> ContextState.Unavailable
                            is DiagnosticReport.Ready -> ContextState.Loaded(report.rules)
                        }
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    ContextState.Error
                }
                withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onDiagnostics(generation, result) }
            }
            monitoringService.launchIo {
                val until = clock()
                val since = until - 30 * 60 * 1000
                val result = try {
                    if (process.startTimeMs <= 0) {
                        ContextState.Unavailable
                    } else {
                        when (val report = source.lifecycle(process.pid, process.startTimeMs, since, until)) {
                            LifecycleReport.Unavailable -> ContextState.Unavailable
                            is LifecycleReport.Ready -> ContextState.Loaded(report.snapshot)
                        }
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    ContextState.Error
                }
                withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onLifecycle(generation, result) }
            }
            monitoringService.launchIo {
                while (isActive) {
                    if (!withContext(uiDispatcher) { liveViewModel.isContextSelection(generation) }) break
                    val result = try { ContextState.Loaded(source.host()) } catch (e: CancellationException) { throw e } catch (_: Exception) { ContextState.Error }
                    val active = withContext(uiDispatcher) {
                        if (!acceptConnection()) return@withContext false
                        liveViewModel.onHost(generation, result)
                        liveViewModel.isContextSelection(generation)
                    }
                    if (!active) break
                    delay(30_000)
                }
            }
        }
        loadRecentBuilds(generation, process)
        monitoringService.launchIo {
            val tail = runtime.tailFor(listOfNotNull(selectedLog), pid)
            withContext(uiDispatcher) {
                if (acceptConnection() && liveViewModel.isContextSelection(generation) && liveViewModel.state.value.daemonLog == selectedLog) {
                    liveViewModel.onTail(pid, tail)
                }
            }
        }
    }

    /** Re-read daemon-scoped recent builds after a shared-core finish (same DB History uses). */
    private fun refreshSelectedRecentBuilds() {
        val detail = liveViewModel.state.value.detail as? DetailState.Selected ?: return
        loadRecentBuilds(liveViewModel.selectionToken(), detail.process)
    }

    private fun loadRecentBuilds(generation: Long, process: GradleProcess) {
        if (process.type != ProcessType.GRADLE_DAEMON && process.type != ProcessType.BAZEL_SERVER) return
        monitoringService.launchIo {
            val builds = try {
                if (process.startTimeMs > 0) {
                    daemonBuildSource?.buildsForDaemon(process.pid, process.startTimeMs, 20)
                } else {
                    null
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                null
            }
            withContext(uiDispatcher) { if (acceptConnection()) liveViewModel.onRecentBuilds(generation, process, builds) }
        }
    }

    fun setVisualTimeRange(range: VisualTimeRange) {
        val request = visualTimelineViewModel.selectRange(range) ?: return
        val durationMs = range.durationMs ?: return
        monitoringService.launchIo {
            val toMs = clock()
            val samples = try {
                processSampleRepository?.samplesInRange(toMs - durationMs, toMs).orEmpty()
            } catch (error: Exception) {
                if (error is CancellationException) throw error
                emptyList()
            }
            withContext(uiDispatcher) {
                if (!acceptConnection()) return@withContext
                visualTimelineViewModel.onSamples(request, range, samples)
            }
        }
    }

    /** A detail health read uses the poll's pin. Refusal is a host failure, not a context error. */
    private fun checkedRemoteRead(frames: FrameExchange, session: RemoteHealthSession?): (String) -> String = { path ->
        val body = frames.get(path)
        if (path.substringBefore('?') == "/v1/health") {
            val rejected = if (session == null) "core health is unavailable" else session.accept(body)
            if (rejected != null) throw RemoteCoreRejected(rejected)
        }
        body
    }

    private suspend fun rejectRemoteDetail(hostGeneration: Long, reason: String) {
        withContext(uiDispatcher) {
            if (hostDirectory.state.value.generation != hostGeneration) return@withContext
            liveViewModel.onConnectionInvalidated()
            hostDirectory.fail(hostGeneration, reason, retry = false)
        }
    }

    private class RemoteCoreRejected(val reason: String) : Exception(reason)

    private fun selectedDaemonTail(result: PollMonitoring.PollResult): DaemonLogTailResult? {
        val detail = liveViewModel.state.value.detail
        val pid = when (detail) {
            is DetailState.Selected -> detail.process.pid
            else -> return null
        }
        return runtime.tailFor(result.daemonLogs, pid)
    }

    companion object {
        /** Build a fully wired desktop service via the application composition root. */
        fun create(): WatcherService = AppContainer().createDesktopService()

        internal fun forTests(
            runtime: WatcherRuntime,
            buildRepository: BuildRepository,
            retentionRepository: RetentionRepository,
            settingsRepository: SettingsRepository = SettingsStore(),
            clock: () -> Long = System::currentTimeMillis,
            pollAction: suspend () -> PollMonitoring.PollResult = { runtime.pollOnce() },
            updateService: UpdateService = UpdateService.inactive(),
            mcpServerFactory: () -> io.github.cdsap.daemonitor.mcp.DaemonitorMcpServer,
            uiDispatcher: CoroutineDispatcher = Dispatchers.Main,
            ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
            daemonBuildSource: DaemonBuildSource? = null,
            hostContextSource: HostContextSource? = null,
            processSampleRepository: RetainedProcessSampleRepository? = null,
            remoteFrames: (String) -> FrameExchange = { alias -> SshFrames(alias) },
        ): WatcherService {
            return WatcherService(
                runtime = runtime,
                hostContextSource = hostContextSource,
                historyService = HistoryService(buildRepository),
                settingsService = SettingsService(settingsRepository, retentionRepository, clock),
                mcpController = McpServiceController.create(mcpServerFactory),
                updateService = updateService,
                monitoringService = MonitoringService(
                    pollAction = pollAction,
                    ioDispatcher = ioDispatcher,
                ),
                uiDispatcher = uiDispatcher,
                clock = clock,
                daemonBuildSource = daemonBuildSource,
                processSampleRepository = processSampleRepository,
                remoteFrames = remoteFrames,
            )
        }
    }
}
