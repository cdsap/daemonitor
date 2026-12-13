package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.platform.AppDirectories
import java.io.PrintStream
import java.nio.file.Files
import java.nio.file.Path
import java.util.concurrent.TimeUnit
import kotlin.io.path.isExecutable
import kotlin.io.path.isRegularFile

/** App Store builds execute only the signed nested helper, never a resource or PATH copy. */
fun findAppStoreCoredBinary(
    resourcesDirectory: String? = System.getProperty("compose.application.resources.dir"),
): Path? {
    val resources = resourcesDirectory?.takeIf(String::isNotBlank)?.let(Path::of)?.toAbsolutePath()?.normalize()
        ?: return null
    val contents = resources.parent?.parent ?: return null
    if (contents.fileName?.toString() != "Contents" || resources.parent.fileName.toString() != "app") return null
    val helper = contents.resolve("MacOS/daemonitor-cored")
    return helper.takeIf { it.isRegularFile() && it.isExecutable() && !Files.isSymbolicLink(it) }
}

/**
 * Start a child owned by this sandboxed host. Do not attach to a pre-existing core or fall back
 * to another collector. Retain the Process rather than rediscovering it via sandboxed process APIs.
 */
fun launchAppStoreCore(
    database: Path,
    retentionDays: Long = RetentionPolicy.DEFAULT.defaultDays,
    socket: Path = Path.of(System.getProperty("java.io.tmpdir"), "dm-${ProcessHandle.current().pid()}.sock"),
    error: PrintStream = System.err,
    findBinary: () -> Path? = ::findAppStoreCoredBinary,
    start: (Path, Path, Path, Long) -> Process = { binary, sock, db, days ->
        ProcessBuilder(
            binary.toAbsolutePath().toString(),
            "-socket", sock.toAbsolutePath().toString(),
            "-db", db.toAbsolutePath().toString(),
            "-retention", "${days * 24}h",
        ).redirectOutput(ProcessBuilder.Redirect.DISCARD)
            .redirectError(ProcessBuilder.Redirect.INHERIT)
            .start()
    },
    fetch: (Path, String) -> String = ::unixHttpGet,
    waitHealthyMs: Long = 5_000,
): GoCoreResolveResult {
    val binary = findBinary() ?: throw GoCoreUnavailableException(
        "App Store helper missing or not executable at Contents/MacOS/daemonitor-cored",
    )
    var child: Process? = null
    try {
        Files.createDirectories(socket.toAbsolutePath().parent)
        val process = start(binary, socket, database, RetentionPolicy.DEFAULT.clamp(retentionDays))
        child = process
        error.println("Starting sandboxed daemonitor-cored (pid=${process.pid()}, socket=$socket)…")
        val healthy = pollUntil(waitHealthyMs) {
            if (!process.isAlive) {
                throw GoCoreUnavailableException("App Store helper exited with status ${process.exitValue()}; see helper stderr")
            }
            isGoCoreHealthy(socket, fetch) && runCatching {
                GoCoreSnapshotParser.parseHealth(fetch(socket, "/v1/health")).pid == process.pid()
            }.getOrDefault(false)
        }
        if (!healthy) throw GoCoreUnavailableException("App Store helper failed its health check at $socket; see helper stderr")
        return GoCoreResolveResult(
            wireGoCore(socket, database, AppDirectories.system.databasePath, fetch, CoreTransport.LOCAL),
            startedCore = true,
            onClose = { stopOwnedCore(process) },
        )
    } catch (failure: Exception) {
        child?.let(::stopOwnedCore)
        throw GoCoreUnavailableException("Cannot launch sandboxed daemonitor-cored: ${failure.message}", failure)
    }
}

private fun stopOwnedCore(process: Process) {
    if (!process.isAlive) return
    process.destroy()
    if (!process.waitFor(2, TimeUnit.SECONDS)) {
        process.destroyForcibly()
        check(process.waitFor(2, TimeUnit.SECONDS)) { "App Store helper did not stop" }
    }
}
