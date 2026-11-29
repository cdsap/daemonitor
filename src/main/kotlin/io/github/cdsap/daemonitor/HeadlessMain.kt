@file:JvmName("DaemonitorHeadless")

package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.PollMonitoring
import io.github.cdsap.daemonitor.config.MonitoringConfig
import io.github.cdsap.daemonitor.coreipc.GoCoreUnavailableException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.runBlocking
import java.io.InputStream
import java.io.PrintStream
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

internal object HeadlessLauncher {
    fun run(
        args: Array<String>,
        output: PrintStream = System.out,
        error: PrintStream = System.err,
        input: InputStream = System.`in`,
    ): Int {
        val options = DesktopLaunchOptions.parse(args, error) ?: return 2
        if (options.help) {
            output.println(DesktopLaunchOptions.USAGE)
            return 0
        }
        val resolved = options.resolveCore(error)
        resolved.wiring.banner?.let(error::println)

        HeadlessMacMode.configure()
        return options.openContainer(resolved).use { container ->
            runHeadless(container, output, error, input)
        }
    }

    private fun runHeadless(
        container: AppContainer,
        output: PrintStream,
        error: PrintStream,
        input: InputStream,
    ): Int {
        val runtime = container.runtime
        val retentionDays = container.settingsService.load().retentionDays
        val terminal = HeadlessTerminalUi(
            output = output,
            input = input,
            clearScreen = isInteractiveTerminal(),
            colorEnabled = isInteractiveTerminal(),
        )
        val pollingThread = Thread.currentThread()
        val running = AtomicBoolean(true)
        val cleanupFinished = CountDownLatch(1)
        val shutdownHook = Thread({
            running.set(false)
            pollingThread.interrupt()
            cleanupFinished.await(SHUTDOWN_TIMEOUT_SECONDS, TimeUnit.SECONDS)
        }, "daemonitor-headless-shutdown")
        val tray = HeadlessTray.install(
            onOpen = {
                runCatching { DesktopModeSwitcher.launch() }
                    .onSuccess {
                        running.set(false)
                        pollingThread.interrupt()
                    }
                    .onFailure { error.println("Daemonitor desktop launch failed: ${it.message}") }
            },
            onQuit = {
                running.set(false)
                pollingThread.interrupt()
            },
            error = error,
        )

        return try {
            container.settingsService.purgeNow(retentionDays)
            Runtime.getRuntime().addShutdownHook(shutdownHook)
            var lastResult = PollMonitoring.PollResult(emptyList(), emptyList(), false)
            var pollError: String? = null
            runBlocking {
                while (currentCoroutineContext().isActive && running.get()) {
                    runCatching { runtime.pollOnce() }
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
                    terminal.render(lastResult, System.currentTimeMillis(), pollError)
                    if (terminal.shouldQuit()) break
                    delay(MonitoringConfig.DEFAULT.pollInterval)
                }
            }
            0
        } catch (_: InterruptedException) {
            0
        } catch (_: CancellationException) {
            0
        } finally {
            try {
                tray.close()
            } finally {
                cleanupFinished.countDown()
                runCatching { Runtime.getRuntime().removeShutdownHook(shutdownHook) }
            }
        }
    }

    private fun isInteractiveTerminal(): Boolean =
        System.console() != null ||
            (!System.getenv("TERM").isNullOrBlank() && System.getenv("TERM") != "dumb")

    private const val SHUTDOWN_TIMEOUT_SECONDS = 5L
}

fun main(args: Array<String>) {
    PosixStopSignals.ensureDeliverable()
    val exitCode = HeadlessLauncher.run(args)
    if (exitCode != 0) kotlin.system.exitProcess(exitCode)
}
