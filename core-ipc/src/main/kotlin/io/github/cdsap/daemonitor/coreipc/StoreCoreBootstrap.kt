package io.github.cdsap.daemonitor.coreipc

import java.nio.file.Files
import java.nio.file.Path
import java.util.UUID
import java.util.concurrent.TimeUnit
import kotlin.io.path.isExecutable
import kotlin.io.path.isRegularFile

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
    val binary = resourcesDirectory?.let { Path.of(it).resolve(daemonitorCoredBinaryName()) }
    check(binary != null && binary.isRegularFile() && binary.isExecutable()) {
        "Mac App Store bundled collector is unavailable"
    }
    // Unique endpoint prevents connection to any pre-existing helper, including
    // one launched by a direct-channel build. Keep the name short for AF_UNIX.
    val socket = defaultSocket.resolveSibling("store-${UUID.randomUUID().toString().take(8)}.sock")
    Files.createDirectories(socket.parent)
    val helper = OwnedStoreHelper(start(binary, socket, database, retentionDays), socket)
    try {
        check(waitForGoCoreHealthy(socket, fetch, waitHealthyMs)) {
            "Mac App Store bundled collector did not become ready"
        }
        val health = io.github.cdsap.daemonitor.json.Json.parse(fetch(socket, "/v1/health")) as? io.github.cdsap.daemonitor.json.JsonObject
        check(health?.string("distribution") == "APP_STORE") { "Bundled collector has the wrong distribution policy" }
        return GoCoreResolveResult(
            wireGoCore(socket, database, fetch = fetch, transport = CoreTransport.LOCAL),
            startedCore = true,
            ownedHelper = helper,
        )
    } catch (failure: Throwable) {
        helper.close()
        throw failure
    }
}

private fun startStoreCore(binary: Path, socket: Path, database: Path, retentionDays: Long): Process =
    ProcessBuilder(
        binary.toAbsolutePath().toString(),
        "-socket", socket.toAbsolutePath().toString(),
        "-db", database.toAbsolutePath().toString(),
        "-retention", "${io.github.cdsap.daemonitor.config.RetentionPolicy.DEFAULT.clamp(retentionDays) * 24}h",
    ).redirectOutput(ProcessBuilder.Redirect.DISCARD)
        .redirectError(ProcessBuilder.Redirect.DISCARD)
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
