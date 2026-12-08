package io.github.cdsap.daemonitor.remote

import io.github.cdsap.daemonitor.application.isStrictSshFailure
import io.github.cdsap.daemonitor.application.sshBridgeArgv
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.nio.charset.StandardCharsets

interface FrameExchange : AutoCloseable {
    fun get(path: String): String
}

/** One OpenSSH process speaking the read-only bridge. Close ends ssh, not the remote core. */
class SshFrames(alias: String) : FrameExchange {
    private val process: Process
    private val output: BufferedReader

    init {
        val argv = sshBridgeArgv(alias) ?: error("ssh alias is not allowed")
        process = ProcessBuilder(argv).redirectErrorStream(false).start()
        output = BufferedReader(InputStreamReader(process.inputStream, StandardCharsets.UTF_8))
    }

    override fun get(path: String): String {
        if (!path.startsWith("/v1/") || path.contains('%') || path.contains("..") || path.contains('\\')) {
            error("path is not allowed")
        }
        val encoded = """{"version":1,"id":"desktop","method":"GET","path":${JsonString(path)}}"""
        synchronized(process) {
            process.outputStream.write((encoded + "\n").toByteArray(StandardCharsets.UTF_8))
            process.outputStream.flush()
            val line = output.readLine()
            if (line == null) {
                val err = process.errorStream.readNBytes(512).toString(StandardCharsets.UTF_8).trim()
                error(err.ifBlank { "ssh closed" })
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

    override fun close() {
        process.destroy()
    }
}

private fun JsonString(value: String): String = io.github.cdsap.daemonitor.json.JsonString(value).stringify()
