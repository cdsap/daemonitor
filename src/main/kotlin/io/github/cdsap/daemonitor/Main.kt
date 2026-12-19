@file:JvmName("Daemonitor")

package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import io.github.cdsap.daemonitor.ui.settings.LocalJvmAccess
import io.github.cdsap.daemonitor.ui.settings.StoreSetup
import io.github.cdsap.daemonitor.platform.AppDirectories
import java.nio.file.Files
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Window
import androidx.compose.ui.window.WindowPosition
import androidx.compose.ui.window.application
import androidx.compose.ui.window.rememberWindowState
import io.github.cdsap.daemonitor.coreipc.GoCoreResolveResult
import io.github.cdsap.daemonitor.ui.common.AppScaffold
import io.github.cdsap.daemonitor.ui.common.StartupLoadingScreen
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import io.github.cdsap.daemonitor.ui.common.classpathBitmapPainter
import io.github.cdsap.daemonitor.ui.history.HistoryScreen
import io.github.cdsap.daemonitor.ui.live.ConnectionsScreen
import io.github.cdsap.daemonitor.ui.live.HostSelector
import io.github.cdsap.daemonitor.ui.live.LiveMonitorScreen
import io.github.cdsap.daemonitor.ui.live.ProcessVisualScreen
import io.github.cdsap.daemonitor.ui.settings.SettingsScreen
import io.github.cdsap.daemonitor.ui.settings.GradleAccess
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Application entry point (U1 scaffold, wired in U7). Obtains a wired [WatcherService] from the
 * composition root, starts polling, and renders the tabbed UI. The Historical tab is wired in U8.
 */
fun main(args: Array<String>) {
    if (args.firstOrNull() == "--mcp") {
        val policy = CapabilityPolicy.current
        policy.requireAllowed(policy.mcp)
        DaemonitorMcpStdio.run()
        return
    }
    val options = DesktopLaunchOptions.parse(args) ?: kotlin.system.exitProcess(2)
    if (options.help) {
        println(DesktopLaunchOptions.USAGE)
        return
    }
    val resolved = try {
        options.resolveCore()
    } catch (failure: IllegalStateException) {
        System.err.println(failure.message)
        kotlin.system.exitProcess(1)
    } catch (failure: IllegalArgumentException) {
        System.err.println(failure.message)
        kotlin.system.exitProcess(2)
    }
    resolved.wiring.banner?.let(System.err::println)
    val helperShutdown = Thread({ resolved.close() }, "daemonitor-helper-shutdown")
    Runtime.getRuntime().addShutdownHook(helperShutdown)
    try {
        DesktopDockIcon.configure()
        launchDesktop(options, resolved)
    } finally {
        resolved.close()
        runCatching { Runtime.getRuntime().removeShutdownHook(helperShutdown) }
    }
}

private fun launchDesktop(
    options: DesktopLaunchOptions,
    resolved: GoCoreResolveResult,
) = application {
    var container by remember { mutableStateOf<AppContainer?>(null) }
    var service by remember { mutableStateOf<WatcherService?>(null) }
    val shutdownDesktop = {
        val activeService = service
        val activeContainer = container
        service = null
        container = null
        if (activeService != null || activeContainer != null) {
            runBlocking(Dispatchers.IO) {
                withTimeoutOrNull(2_000L) { activeService?.stop() }
                runCatching { activeContainer?.close() }
            }
        }
        resolved.close()
    }
    val windowState = rememberWindowState(
        size = DpSize(1180.dp, 760.dp),
        position = WindowPosition(Alignment.Center),
    )

    Window(
        onCloseRequest = {
            shutdownDesktop()
            resolved.close()
            exitApplication()
        },
        state = windowState,
        title = "Daemonitor",
        icon = classpathBitmapPainter("icon/daemonitor.png"),
    ) {
        DisposableEffect(Unit) {
            onDispose { shutdownDesktop() }
        }
        LaunchedEffect(Unit) {
            val (openedContainer, createdService) = withContext(Dispatchers.IO) {
                val opened = options.openContainer(resolved)
                try {
                    opened to opened.createDesktopService()
                } catch (error: Throwable) {
                    runCatching { opened.close() }
                    throw error
                }
            }
            container = openedContainer
            service = createdService
        }
        DaemonitorContent(service = service, minimize = { windowState.isMinimized = true })
    }
}

@Composable
internal fun DaemonitorContent(
    service: WatcherService?,
    minimize: () -> Unit = {},
) {
    if (service == null) {
        WatcherTheme {
            Surface(modifier = Modifier.fillMaxSize()) {
                StartupLoadingScreen()
            }
        }
        return
    }

    // Start the polling service exactly once, tied to this composition's lifecycle.
    LaunchedEffect(service) { service.start(this) }

    val store = service.capabilities.channel == io.github.cdsap.daemonitor.distribution.DistributionChannel.APP_STORE
    val scope = rememberCoroutineScope()
    var jvm by remember(service) { mutableStateOf(GradleAccess("Checking JVM access…", false, false)) }
    var access by remember(service) { mutableStateOf(GradleAccess("Checking Gradle logs…", false, false)) }
    val dismissal = remember(service) {
        if (store) AppDirectories.system.appSupportDir.resolve("monitoring-setup-dismissed") else null
    }
    var showSetup by remember(service) { mutableStateOf(false) }
    val changeJvm: () -> Unit = {
        val action = if (jvm.connected) StoreLogs.Action.DISCONNECT else StoreLogs.Action.CHOOSE
        jvm = jvm.copy(ready = false)
        scope.launch { jvm = withContext(Dispatchers.IO) { StoreJvm.update(action) } }
    }
    val changeLogs: () -> Unit = {
        val action = if (StoreLogs.connected()) StoreLogs.Action.DISCONNECT else StoreLogs.Action.CHOOSE
        access = GradleAccess(StoreLogs.update(action), StoreLogs.connected())
    }
    LaunchedEffect(service) {
        if (store) {
            jvm = withContext(Dispatchers.IO) { StoreJvm.update(StoreLogs.Action.RESTORE) }
            val status = withContext(Dispatchers.IO) { StoreLogs.update(StoreLogs.Action.RESTORE) }
            access = GradleAccess(status, StoreLogs.connected())
            showSetup = (!jvm.connected || !access.connected) &&
                withContext(Dispatchers.IO) { dismissal != null && Files.notExists(dismissal) }
        }
    }
    val settingsState by service.settingsViewModel.state.collectAsState()
    WatcherTheme(appearance = settingsState.appearance) {
        Surface(modifier = Modifier.fillMaxSize()) {
            val liveState by service.liveViewModel.state.collectAsState()
            AppScaffold(
                settingsNotificationCount = settingsState.updateNotificationCount,
                mcpState = settingsState.mcpState.takeIf { settingsState.mcpAvailable },
                liveContent = {
                    Column(Modifier.fillMaxSize()) {
                        val hosts by service.hostDirectory.state.collectAsState()
                        if (service.capabilities.ssh) HostSelector(hosts, onSelect = service::selectHost)
                        if (store) TextButton(onClick = minimize) { Text("Monitor while minimized") }
                        if (showSetup && dismissal != null) {
                            StoreSetup(jvm, access, changeJvm, changeLogs) {
                                showSetup = false
                                scope.launch(Dispatchers.IO) {
                                    runCatching {
                                        Files.createDirectories(dismissal.parent)
                                        Files.createFile(dismissal)
                                    }
                                }
                            }
                        }
                        CompositionLocalProvider(LocalJvmAccess provides jvm.takeIf { store }) {
                            LiveMonitorScreen(state = liveState, onSelect = service::select)
                        }
                    }
                },
                connectionsContent = if (!service.capabilities.ssh) null else ({
                    val hosts by service.hostDirectory.state.collectAsState()
                    ConnectionsScreen(
                        state = hosts,
                        onSelect = service::selectHost,
                        onAddAlias = service::addSshAlias,
                        onRemoveAlias = service::removeSshAlias,
                    )
                }),
                visualContent = {
                    val visualState by service.visualTimelineViewModel.state.collectAsState()
                    CompositionLocalProvider(LocalJvmAccess provides jvm.takeIf { store }) {
                        ProcessVisualScreen(
                            state = liveState,
                            visualState = visualState,
                            onTimeRange = service::setVisualTimeRange,
                        )
                    }
                },
                historyContent = {
                    val historyState by service.historyViewModel.state.collectAsState()
                    HistoryScreen(
                        state = historyState,
                        onProject = service.historyViewModel::setProject,
                        onTimeRange = service.historyViewModel::setTimeRange,
                        onTool = service.historyViewModel::setTool,
                    )
                },
                settingsContent = {
                    SettingsScreen(
                        showStoreLinks = store,
                        liveState = liveState,
                        jvmAccess = jvm.takeIf { store },
                        onJvmAccess = changeJvm,
                        gradleAccess = access.takeIf { store },
                        onGradleAccess = changeLogs,
                        state = settingsState,
                        onRetentionDays = service.settingsViewModel::setRetentionDays,
                        onAppearance = service.settingsViewModel::setAppearance,
                        onMcpEnabled = service.settingsViewModel::setMcpEnabled,
                        onCheckForUpdates = service.settingsViewModel::checkForUpdates,
                        onOpenUpdate = service.settingsViewModel::openUpdate,
                        onRestartAndUpdate = service.settingsViewModel::restartAndUpdate,
                        onOpenManualDownload = service.settingsViewModel::openManualDownload,
                    )
                },
            )
        }
    }
}
