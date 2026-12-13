package io.github.cdsap.daemonitor.infrastructure.files

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import java.nio.file.Files
import java.nio.file.Path
import java.nio.file.attribute.PosixFilePermissions
import java.util.concurrent.TimeUnit

fun interface DatabaseFilePrivacy {
    fun harden(path: Path, excludeFromBackup: Boolean)
}

/** Best-effort file privacy; backup tooling must never hold database startup indefinitely. */
class LocalDatabaseFilePrivacy(
    private val startProcess: (List<String>) -> Process = { command ->
        ProcessBuilder(command)
            .redirectOutput(ProcessBuilder.Redirect.DISCARD)
            .redirectError(ProcessBuilder.Redirect.DISCARD)
            .start()
    },
    private val timeoutMillis: Long = 250,
    private val onFailure: (String) -> Unit = { System.err.println(it) },
    private val capabilities: CapabilityPolicy = CapabilityPolicy.current,
) : DatabaseFilePrivacy {
    override fun harden(path: Path, excludeFromBackup: Boolean) {
        listOf(path, path.resolveSibling("${path.fileName}-wal"), path.resolveSibling("${path.fileName}-shm"))
            .forEach { file ->
                runCatching { Files.setPosixFilePermissions(file, PosixFilePermissions.fromString("rw-------")) }
            }
        if (!capabilities.externalCommands) return
        if (!excludeFromBackup || !System.getProperty("os.name").startsWith("Mac", ignoreCase = true)) return
        var process: Process? = null
        try {
            process = startProcess(listOf("tmutil", "addexclusion", path.parent.toAbsolutePath().toString()))
            if (!process.waitFor(timeoutMillis, TimeUnit.MILLISECONDS)) {
                onFailure("Daemonitor: backup exclusion timed out")
            } else if (process.exitValue() != 0) {
                onFailure("Daemonitor: backup exclusion failed (exit ${process.exitValue()})")
            }
        } catch (interrupted: InterruptedException) {
            Thread.currentThread().interrupt()
            throw interrupted
        } catch (error: Exception) {
            onFailure("Daemonitor: backup exclusion failed (${error.javaClass.simpleName})")
        } finally {
            if (process?.isAlive == true) process.destroyForcibly()
        }
    }
}
