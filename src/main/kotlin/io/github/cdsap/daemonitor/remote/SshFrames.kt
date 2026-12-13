package io.github.cdsap.daemonitor.remote

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.application.isStrictSshFailure
import io.github.cdsap.daemonitor.application.sshBridgeArgv
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonObject
import java.io.BufferedReader
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStreamReader
import java.nio.charset.StandardCharsets
import java.util.concurrent.Callable
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

interface FrameExchange : AutoCloseable {
    fun get(path: String): String
}

/** One OpenSSH process speaking the read-only bridge. Close ends ssh, not the remote core. */
class SshFrames internal constructor(
    private val process: Process,
) : FrameExchange {
    private val exchangeLock = Any()
    private val output = BufferedReader(InputStreamReader(process.inputStream, StandardCharsets.UTF_8))
    private val reader = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "daemonitor-ssh-frame").apply { isDaemon = true }
    }

    constructor(alias: String) : this(startSsh(alias))

    override fun get(path: String): String {
        if (!path.startsWith("/v1/") || path.contains('%') || path.contains("..") || path.contains('\\')) {
            error("path is not allowed")
        }
        val encoded = """{"version":1,"id":"desktop","method":"GET","path":${JsonString(path)}}"""
        synchronized(exchangeLock) {
            try {
                process.outputStream.write((encoded + "\n").toByteArray(StandardCharsets.UTF_8))
                process.outputStream.flush()
            } catch (_: IOException) {
                error(stderrText().ifBlank { "ssh closed" })
            }
            val line = readResponseLine()
            if (line == null) {
                error(stderrText().ifBlank { "ssh closed" })
            }
            val root = Json.parse(line) as JsonObject
            val status = root.long("status") ?: error("remote status is missing")
            if (status != 200L) {
                val message = root.string("error") ?: "remote status $status"
                if (isStrictSshFailure(message)) error(message)
                error(message)
            }
            return root.string("body") ?: error("remote response has no body")
        }
    }

    /**
     * The response line is read on [reader]. [close] destroys the process without taking
     * [exchangeLock], and the read does not hold the process monitor that [Process.destroyForcibly]
     * uses. A missing line fails after [READ_TIMEOUT_MS].
     */
    private fun readResponseLine(): String? {
        val pending = try {
            reader.submit(Callable { output.readLine() })
        } catch (_: RejectedExecutionException) {
            return null
        }
        return try {
            pending.get(READ_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        } catch (_: TimeoutException) {
            pending.cancel(true)
            process.destroyForcibly()
            error(TIMED_OUT)
        } catch (_: ExecutionException) {
            pending.cancel(true)
            null
        } catch (_: InterruptedException) {
            pending.cancel(true)
            process.destroyForcibly()
            Thread.currentThread().interrupt()
            error(TIMED_OUT)
        }
    }

    /** Bytes already written by ssh. Does not wait for more after the process has exited. */
    private fun stderrText(): String {
        process.waitFor(1, TimeUnit.SECONDS)
        val collected = ByteArrayOutputStream()
        val stream = process.errorStream
        val buf = ByteArray(512)
        while (collected.size() < STDERR_LIMIT) {
            val ready = runCatching { stream.available() }.getOrDefault(0)
            if (ready <= 0) break
            val n = stream.read(buf, 0, minOf(buf.size, ready, STDERR_LIMIT - collected.size()))
            if (n <= 0) break
            collected.write(buf, 0, n)
        }
        return collected.toByteArray().toString(StandardCharsets.UTF_8).trim()
    }

    /** Destroys ssh without taking the read lock, so a blocked [get] can finish. */
    override fun close() {
        process.destroyForcibly()
        reader.shutdownNow()
    }

    companion object {
        internal const val READ_TIMEOUT_MS = 3_000L
        internal const val STDERR_LIMIT = 4096
        internal const val TIMED_OUT = "ssh timed out"
    }
}

private fun startSsh(alias: String): Process {
    val policy = CapabilityPolicy.current
    policy.requireAllowed(policy.ssh)
    val argv = sshBridgeArgv(alias) ?: error("ssh alias is not allowed")
    return ProcessBuilder(argv).redirectErrorStream(false).start()
}

private fun JsonString(value: String): String = io.github.cdsap.daemonitor.json.JsonString(value).stringify()
