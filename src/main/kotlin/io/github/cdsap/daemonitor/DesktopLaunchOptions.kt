package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.coreipc.GoCorePreference
import io.github.cdsap.daemonitor.coreipc.GoCoreResolveResult
import io.github.cdsap.daemonitor.distribution.DistributionChannel
import io.github.cdsap.daemonitor.coreipc.resolveGoCore as resolveGoCoreSession
import io.github.cdsap.daemonitor.platform.AppDirectories
import io.github.cdsap.daemonitor.store.SettingsStore
import java.io.PrintStream
import java.nio.file.Path

/** Parsed launch options for the desktop application. */
data class DesktopLaunchOptions(
    val help: Boolean = false,
    val databasePath: Path? = null,
    val coreSocket: Path? = null,
    val jvmCollector: Boolean = false,
) {
    fun resolveDatabasePath(): Path =
        databasePath ?: AppDirectories.system.databasePath

    fun goCorePreference(distribution: DistributionChannel = BuildInfo.current.distribution): GoCorePreference = when {
        distribution == DistributionChannel.APP_STORE -> {
            require(!jvmCollector && coreSocket == null) { "App Store builds require the signed bundled core" }
            GoCorePreference.PreferGo
        }
        jvmCollector -> GoCorePreference.JvmCollector
        coreSocket != null -> GoCorePreference.ExplicitSocket(coreSocket)
        else -> GoCorePreference.PreferGo
    }

    fun resolveCore(error: PrintStream = System.err): GoCoreResolveResult {
        val retentionDays = RetentionPolicy.DEFAULT.clamp(
            SettingsStore(AppDirectories.system.settingsPath).load().retentionDays,
        )
        val preference = goCorePreference()
        return resolveGoCoreSession(
            preference,
            resolveDatabasePath(),
            retentionDays = retentionDays,
            error = error,
        )
    }

    fun openContainer(resolved: GoCoreResolveResult): AppContainer {
        val wiring = resolved.wiring
        val store = BuildInfo.current.distribution == DistributionChannel.APP_STORE
        return AppContainer(
            databasePath = resolveDatabasePath(),
            processSource = wiring.processSource?.let { source ->
                if (store && source is io.github.cdsap.daemonitor.coreipc.GoCoreProcessSource) StoreJvmSource(source)
                else source
            },
            logSource = if (store) StoreLogs else wiring.logSource,
            daemonBuildSource = wiring.daemonBuildSource,
            mode = if (store) io.github.cdsap.daemonitor.application.MonitoringMode.HostGradleLogs else wiring.mode,
        )
    }

    companion object {
        val USAGE = """
            Usage: daemonitor [options]

            Options:
              -h, --help       Show this help.
              --db PATH        Store data in this SQLite database.
              --core-socket PATH
                               Use an existing daemonitor-cored socket for observation
                               (may be forwarded; no local DB import or process control).
              --jvm-collector  Force the in-process JVM collector (skip Go core).

            By default, attaches to daemonitor-cored (auto-starts when packaged/on PATH).
            Live heap for daemons uses cored's jcmd/jstat probe (JDK tools on PATH / JAVA_HOME).
        """.trimIndent()

        fun parse(args: Array<String>, error: PrintStream = System.err): DesktopLaunchOptions? {
            var options = DesktopLaunchOptions()
            var index = 0
            while (index < args.size) {
                val arg = args[index]
                options = when (arg) {
                    "--help", "-h" -> options.copy(help = true)
                    "--db" -> {
                        val value = nextValue(args, ++index, arg, error) ?: return null
                        options.copy(databasePath = Path.of(value).toAbsolutePath().normalize())
                    }
                    "--core-socket" -> {
                        val value = nextValue(args, ++index, arg, error) ?: return null
                        options.copy(coreSocket = Path.of(value).toAbsolutePath().normalize())
                    }
                    "--jvm-collector" -> options.copy(jvmCollector = true)
                    else -> {
                        error.println("Unknown option: $arg")
                        error.println("Use --help for usage.")
                        return null
                    }
                }
                index++
            }
            return options
        }

        private fun nextValue(
            args: Array<String>,
            index: Int,
            option: String,
            error: PrintStream,
        ): String? {
            if (index >= args.size || args[index].startsWith("-")) {
                error.println("Missing value for $option")
                error.println("Use --help for usage.")
                return null
            }
            return args[index]
        }
    }
}
