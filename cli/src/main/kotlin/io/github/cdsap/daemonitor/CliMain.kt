@file:JvmName("DaemonitorCli")

package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.PollMonitoring
import io.github.cdsap.daemonitor.config.MonitoringConfig
import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.coreipc.GoCorePreference
import io.github.cdsap.daemonitor.coreipc.GoCoreUnavailableException
import io.github.cdsap.daemonitor.coreipc.resolveGoCore
import io.github.cdsap.daemonitor.platform.AppDirectories
import io.github.cdsap.daemonitor.store.SettingsStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.runBlocking
import java.io.InputStream
import java.io.PrintStream
import java.nio.file.Path
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds

internal object CliLauncher {
    fun run(
        args: Array<String>,
        output: PrintStream = System.out,
        error: PrintStream = System.err,
        input: InputStream = System.`in`,
    ): Int {
        val options = parse(args, output, error) ?: return 2
        if (options.help) {
            output.println(USAGE)
            return 0
        }
        if (options.version) {
            output.println(BuildInfo.current.version)
            return 0
        }

        val databasePath =
            options.databasePath ?: AppDirectories.system.databasePath
        val preference = when {
            options.jvmCollector -> GoCorePreference.JvmCollector
            options.coreSocket != null -> GoCorePreference.ExplicitSocket(options.coreSocket)
            else -> GoCorePreference.PreferGo
        }
        val retentionDays = RetentionPolicy.DEFAULT.clamp(
            options.retentionDays
                ?: SettingsStore(AppDirectories.system.settingsPath).load().retentionDays,
        )
        val resolved = resolveGoCore(
            preference,
            databasePath,
            retentionDays = retentionDays,
            error = error,
        )
        resolved.wiring.banner?.let(error::println)

        return CoreContainer(
            databasePath = databasePath,
            processSource = resolved.wiring.processSource,
            logSource = resolved.wiring.logSource,
            mode = resolved.wiring.mode,
        ).use { container ->
            runMonitor(container, options, output, error, input)
        }
    }

    private fun runMonitor(
        container: CoreContainer,
        options: CliOptions,
        output: PrintStream,
        error: PrintStream,
        input: InputStream,
    ): Int {
        val interactive = isInteractiveTerminal()
        val colorEnabled = options.colorEnabled ?: interactive
        val pollInterval = options.pollInterval ?: MonitoringConfig.DEFAULT.pollInterval
        val terminal = if (options.collectOnly) {
            null
        } else {
            // Clear whenever we are on a real console, even with --plain/--no-color, so the
            // live table rewrites in place. Keep appending (no clear) for redirected/piped
            // output where console is null but TERM is still set.
            val clearScreen = interactive && (colorEnabled || System.console() != null)
            HeadlessTerminalUi(
                output = output,
                input = input,
                clearScreen = clearScreen,
                colorEnabled = colorEnabled,
                pollInterval = pollInterval,
            )
        }
        val running = AtomicBoolean(true)
        val pollingThread = Thread.currentThread()
        val cleanupFinished = CountDownLatch(1)
        val shutdownHook = Thread({
            running.set(false)
            pollingThread.interrupt()
            cleanupFinished.await(SHUTDOWN_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        }, "daemonitor-cli-shutdown")

        return try {
            val retentionDays = options.retentionDays ?: container.settingsService.load().retentionDays
            container.settingsService.purgeNow(retentionDays)
            Runtime.getRuntime().addShutdownHook(shutdownHook)
            var lastResult = PollMonitoring.PollResult(emptyList(), emptyList(), false)
            var pollError: String? = null
            runBlocking {
                while (currentCoroutineContext().isActive && running.get()) {
                    if (terminal?.shouldQuit() == true) break
                    runCatching { container.runtime.pollOnce() }
                        .onSuccess {
                            lastResult = it
                            pollError = null
                        }
                        .onFailure { failure ->
                            if (ShutdownInterrupts.matches(failure)) {
                                running.set(false)
                                Thread.currentThread().interrupt()
                            } else {
                                val coreDown = failure as? GoCoreUnavailableException
                                    ?: failure.cause as? GoCoreUnavailableException
                                if (coreDown != null) {
                                    pollError = coreDown.message
                                    error.println(coreDown.message)
                                } else {
                                    pollError = failure.message ?: failure::class.simpleName ?: "unknown error"
                                    error.println("Daemonitor poll failed: $pollError")
                                }
                            }
                        }
                    if (!running.get()) break
                    terminal?.render(lastResult, System.currentTimeMillis(), pollError)
                    delay(pollInterval)
                }
            }
            0
        } catch (_: InterruptedException) {
            0
        } catch (_: CancellationException) {
            0
        } finally {
            cleanupFinished.countDown()
            runCatching { Runtime.getRuntime().removeShutdownHook(shutdownHook) }
        }
    }

    private fun parse(args: Array<String>, output: PrintStream, error: PrintStream): CliOptions? {
        var options = CliOptions()
        var index = 0
        while (index < args.size) {
            val arg = args[index]
            options = when (arg) {
                "--help", "-h" -> options.copy(help = true)
                "--version", "-v" -> options.copy(version = true)
                "--plain", "--no-color" -> options.copy(colorEnabled = false)
                "--collect-only" -> options.copy(collectOnly = true)
                "--db" -> options.copy(
                    databasePath = nextValue(args, ++index, arg, error, output)
                        ?.let(Path::of)
                        ?.toAbsolutePath()
                        ?.normalize()
                        ?: return null,
                )
                "--poll-interval" -> options.copy(
                    pollInterval = nextValue(args, ++index, arg, error, output)
                        ?.toLongOrNull()
                        ?.takeIf { it > 0 }
                        ?.seconds
                        ?: return invalidValue(arg, error, output),
                )
                "--retention" -> options.copy(
                    retentionDays = nextValue(args, ++index, arg, error, output)
                        ?.toLongOrNull()
                        ?.takeIf { it in RetentionPolicy.DEFAULT.minDays..RetentionPolicy.DEFAULT.maxDays }
                        ?: return invalidValue(arg, error, output),
                )
                "--core-socket" -> options.copy(
                    coreSocket = nextValue(args, ++index, arg, error, output)
                        ?.let(Path::of)
                        ?.toAbsolutePath()
                        ?.normalize()
                        ?: return null,
                )
                "--jvm-collector" -> options.copy(jvmCollector = true)
                else -> return unknownOption(arg, error, output)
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
        output: PrintStream,
    ): String? {
        if (index >= args.size || args[index].startsWith("-")) {
            error.println("Missing value for $option")
            output.println("Use --help for usage.")
            return null
        }
        return args[index]
    }

    private fun invalidValue(option: String, error: PrintStream, output: PrintStream): Nothing? {
        error.println("Invalid value for $option")
        output.println("Use --help for usage.")
        return null
    }

    private fun unknownOption(option: String, error: PrintStream, output: PrintStream): Nothing? {
        error.println("Unknown option: $option")
        output.println("Use --help for usage.")
        return null
    }

    private fun isInteractiveTerminal(): Boolean =
        System.console() != null ||
            (!System.getenv("TERM").isNullOrBlank() && System.getenv("TERM") != "dumb")

    private data class CliOptions(
        val help: Boolean = false,
        val version: Boolean = false,
        val colorEnabled: Boolean? = null,
        val collectOnly: Boolean = false,
        val databasePath: Path? = null,
        val pollInterval: Duration? = null,
        val retentionDays: Long? = null,
        val coreSocket: Path? = null,
        val jvmCollector: Boolean = false,
    )

    private const val SHUTDOWN_TIMEOUT_SECONDS = 5L
    private val USAGE = """
        Usage: daemonitor-cli [options]

        Monitor Gradle-related processes in the terminal.

        Options:
          -h, --help       Show this help.
          -v, --version    Show the Daemonitor version.
          --plain          Disable ANSI colors (interactive TTY still clears).
          --no-color       Alias for --plain.
          --collect-only   Collect and persist without rendering terminal output.
          --db PATH        Store data in this SQLite database.
          --poll-interval SECONDS
                           Poll at this interval (default: 2).
          --retention DAYS
                           Retain history for this many days (1-90).
          --core-socket PATH
                           Use this daemonitor-cored socket (default: app-dir socket;
                           starts bundled cored when needed).
          --jvm-collector  Force the in-process JVM collector (skip Go core).

        By default, attaches to daemonitor-cored (auto-starts when packaged/on PATH).
        When the core's db_path matches --db (default: app watcher.db), the core owns
        sample/build writes. Live heap for Gradle/Kotlin daemons uses cored's jcmd/jstat
        probe (JDK tools on PATH or JAVA_HOME).

        Press q to quit.
    """.trimIndent()
}

fun main(args: Array<String>) {
    PosixStopSignals.ensureDeliverable()
    val exitCode = CliLauncher.run(args)
    if (exitCode != 0) kotlin.system.exitProcess(exitCode)
}
