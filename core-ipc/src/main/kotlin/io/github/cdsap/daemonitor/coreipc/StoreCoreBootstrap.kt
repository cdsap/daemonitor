package io.github.cdsap.daemonitor.coreipc

import java.nio.file.Files
import java.nio.file.Path
import java.util.UUID
import java.util.concurrent.TimeUnit

/** Store sessions never reuse a direct-channel core or search PATH for executable code. */
internal fun resolveOwnedStoreCore(
    database: Path,
    defaultSocket: Path,
    retentionDays: Long,
    fetch: (Path, String) -> String,
    waitHealthyMs: Long,
    resourcesDirectory: String? = System.getProperty("compose.application.resources.dir"),
    start: (Path, Path, Path, Long) -> Process = ::startStoreCore,
): GoCoreResolveResult {
    val socket = defaultSocket.resolveSibling("dm-${UUID.randomUUID().toString().take(8)}.sock")
    io.github.cdsap.daemonitor.platform.validateCoreSocketPath(socket)
    return launchAppStoreCore(
        database, retentionDays, socket,
        findBinary = { findAppStoreCoredBinary(resourcesDirectory) },
        start = start, fetch = fetch, waitHealthyMs = waitHealthyMs,
    )
}

private fun startStoreCore(binary: Path, socket: Path, database: Path, retentionDays: Long): Process =
    ProcessBuilder(
        binary.toAbsolutePath().toString(),
        "-socket", socket.toAbsolutePath().toString(),
        "-db", database.toAbsolutePath().toString(),
        "-retention", "${io.github.cdsap.daemonitor.config.RetentionPolicy.DEFAULT.clamp(retentionDays) * 24}h",
    ).redirectOutput(ProcessBuilder.Redirect.DISCARD)
        .redirectError(ProcessBuilder.Redirect.INHERIT)
        .start()

/** Uses the process we started, never command-line enumeration or a peer-supplied PID. */
internal class OwnedStoreHelper(private val process: Process, private val socket: Path) : AutoCloseable {
    @Synchronized
    override fun close() {
        process.destroy()
        try {
            if (!process.waitFor(2, TimeUnit.SECONDS)) {
                process.destroyForcibly()
                process.waitFor(2, TimeUnit.SECONDS)
            }
        } finally {
            if (!process.isAlive) Files.deleteIfExists(socket)
        }
    }
}
