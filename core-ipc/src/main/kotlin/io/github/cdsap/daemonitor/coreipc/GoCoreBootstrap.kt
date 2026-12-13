package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.config.RetentionPolicy
import io.github.cdsap.daemonitor.platform.AppDirectories
import io.github.cdsap.daemonitor.platform.validateCoreSocketPath
import java.io.PrintStream
import java.nio.file.Files
import java.nio.file.Path
import java.util.concurrent.TimeUnit
import kotlin.io.path.Path
import kotlin.io.path.exists
import kotlin.io.path.isExecutable
import kotlin.io.path.isRegularFile

/**
 * How the client chooses between Go core IPC and the in-process JVM collector.
 *
 * Default is [PreferGo]: attach to the app-dir socket (starting bundled `daemonitor-cored`
 * when needed), and fall back to the JVM collector if the core cannot be reached.
 */
sealed class GoCorePreference {
    data object PreferGo : GoCorePreference()
    data object JvmCollector : GoCorePreference()
    data class ExplicitSocket(val path: Path, val transport: CoreTransport = CoreTransport.UNKNOWN) : GoCorePreference()
}

data class GoCoreResolveResult(
    val wiring: GoCoreWiring,
    /** True when this process started `daemonitor-cored`; DIRECT leaves it running for later clients. */
    val startedCore: Boolean = false,
    /** Store helpers are owned by this desktop session and must stop on Quit. */
    val ownedHelper: AutoCloseable? = null,
) : AutoCloseable {
    override fun close() { ownedHelper?.close() }
}

/**
 * Resolve Go-core wiring for launch.
 *
 * - [GoCorePreference.JvmCollector] → empty wiring (JVM collector).
 * - [GoCorePreference.ExplicitSocket] → require that socket; unknown/SSH transports never start a local core.
 * - [GoCorePreference.PreferGo] → default app socket; start cored if needed; JVM fallback on failure.
 *
 * [retentionDays] is clamped with [RetentionPolicy.DEFAULT] and passed as `-retention` when starting
 * (or restarting) cored. Retention changes may restart only an explicitly local core with
 * verified shared storage. Unverified/legacy connections never authorize local process actions.
 */
fun resolveGoCore(
    preference: GoCorePreference,
    databasePath: Path,
    retentionDays: Long = RetentionPolicy.DEFAULT.defaultDays,
    defaultDatabase: Path = AppDirectories.system.databasePath,
    defaultSocket: Path = AppDirectories.system.coreSocketPath,
    error: PrintStream = System.err,
    fetch: (Path, String) -> String = ::unixHttpGet,
    findBinary: () -> Path? = ::findDaemonitorCoredBinary,
    startCore: (binary: Path, socket: Path, db: Path, retentionDays: Long) -> Boolean = ::startDaemonitorCored,
    stopCore: (socket: Path, pid: Long?) -> Boolean = ::stopDaemonitorCored,
    waitHealthyMs: Long = 5_000L,
): GoCoreResolveResult {
    if (!CapabilityPolicy.current.backgroundRelaunch) {
        check(preference == GoCorePreference.PreferGo) {
            "Mac App Store monitoring requires the bundled collector; custom sockets and JVM fallback are unavailable"
        }
        // The sandbox container's Application Support path can exceed macOS's
        // AF_UNIX path limit. The app's sandbox temp directory is shorter.
        val storeSocket = Path(System.getProperty("java.io.tmpdir")).resolve("daemonitor.sock")
        return resolveOwnedStoreCore(databasePath, storeSocket, retentionDays, fetch, waitHealthyMs)
    }
    when (preference) {
        GoCorePreference.JvmCollector -> return GoCoreResolveResult(GoCoreWiring())
        is GoCorePreference.ExplicitSocket,
        GoCorePreference.PreferGo,
        -> Unit
    }

    val socket = when (preference) {
        is GoCorePreference.ExplicitSocket -> preference.path
        else -> defaultSocket
    }
    validateCoreSocketPath(socket)
    val transport = (preference as? GoCorePreference.ExplicitSocket)?.transport ?: CoreTransport.LOCAL
    val requireCore = preference is GoCorePreference.ExplicitSocket
    val days = RetentionPolicy.DEFAULT.clamp(retentionDays)
    val expectedRetentionMs = days * RetentionPolicy.MILLIS_PER_DAY

    if (isGoCoreHealthy(socket, fetch)) {
        val healthBody = runCatching { fetch(socket, "/v1/health") }.getOrNull()
        val health = healthBody?.let(GoCoreSnapshotParser::parseHealth)
        val actualRetentionMs = health?.retentionMs
        if (actualRetentionMs == expectedRetentionMs || !coreOwnsDatabase(databasePath, transport, health)) {
            return GoCoreResolveResult(wireGoCore(socket, databasePath, defaultDatabase, fetch, transport))
        }
        error.println(
            "daemonitor-cored retention mismatch" +
                " (running=${actualRetentionMs?.let { "${it}ms" } ?: "unknown"}," +
                " settings=${days}d); restarting…",
        )
        stopCore(socket, null)
        waitForGoCoreStopped(socket, fetch, waitHealthyMs)
    }

    val binary = if (transport == CoreTransport.LOCAL) findBinary() else null
    var started = false
    if (binary != null) {
        Files.createDirectories(socket.parent)
        error.println("Starting daemonitor-cored ($binary)…")
        started = startCore(binary, socket, databasePath, days)
        if (started && waitForGoCoreHealthy(socket, fetch, waitHealthyMs)) {
            return GoCoreResolveResult(wireGoCore(socket, databasePath, defaultDatabase, fetch, transport), startedCore = true)
        }
    }

    if (requireCore) {
        error.println(
            "Go core unavailable at $socket" +
                if (binary == null) " (daemonitor-cored binary not found)" else " (started but health check failed)",
        )
        // Still wire so poll surfaces GoCoreUnavailableException with a clear message.
        return GoCoreResolveResult(wireGoCore(socket, databasePath, defaultDatabase, fetch, transport), startedCore = started)
    }

    error.println(
        "daemonitor-cored unavailable" +
            (if (binary == null) " (binary not found)" else "") +
            "; using in-process JVM collector",
    )
    return GoCoreResolveResult(GoCoreWiring())
}

internal fun isGoCoreHealthy(
    socket: Path,
    fetch: (Path, String) -> String = ::unixHttpGet,
): Boolean {
    if (!socket.exists()) return false
    return runCatching {
        val body = fetch(socket, "/v1/health")
        body.contains("\"status\"") && (body.contains("ok") || body.contains("OK"))
    }.getOrDefault(false)
}

internal fun waitForGoCoreHealthy(
    socket: Path,
    fetch: (Path, String) -> String,
    timeoutMs: Long,
): Boolean = pollUntil(timeoutMs) { isGoCoreHealthy(socket, fetch) }

internal fun waitForGoCoreStopped(
    socket: Path,
    fetch: (Path, String) -> String,
    timeoutMs: Long,
): Boolean = pollUntil(timeoutMs) { !isGoCoreHealthy(socket, fetch) }

internal fun pollUntil(
    timeoutMs: Long,
    nanoTime: () -> Long = System::nanoTime,
    sleep: (Long) -> Unit = Thread::sleep,
    predicate: () -> Boolean,
): Boolean {
    val deadline = nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
    while (nanoTime() < deadline) {
        if (predicate()) return true
        sleep(50)
    }
    return predicate()
}

/** Host-arch binary name for the current OS. */
fun daemonitorCoredBinaryName(): String =
    if (System.getProperty("os.name").startsWith("Windows", ignoreCase = true)) {
        "daemonitor-cored.exe"
    } else {
        "daemonitor-cored"
    }

/**
 * Locate a packaged or PATH-installed `daemonitor-cored`.
 *
 * Search order: Compose app resources → install `bin/` beside the running JAR → `PATH`.
 */
fun findDaemonitorCoredBinary(): Path? {
    val name = daemonitorCoredBinaryName()
    val candidates = ArrayList<Path>()

    System.getProperty("compose.application.resources.dir")
        ?.takeIf { it.isNotBlank() }
        ?.let { candidates.add(Path(it).resolve(name)) }

    runCatching {
        val codeSource = GoCorePreference::class.java.protectionDomain?.codeSource?.location ?: return@runCatching
        val jarOrDir = java.nio.file.Path.of(codeSource.toURI())
        // …/lib/foo.jar → …/bin/daemonitor-cored
        val libDir = jarOrDir.parent
        if (libDir != null && libDir.fileName?.toString() == "lib") {
            candidates.add(libDir.parent.resolve("bin").resolve(name))
        }
        // also try sibling of jar
        if (libDir != null) {
            candidates.add(libDir.resolve(name))
        }
    }

    candidates.addAll(pathLookup(name))

    return candidates.firstOrNull { it.isRegularFile() && (it.isExecutable() || name.endsWith(".exe")) }
}

private fun pathLookup(name: String): List<Path> {
    val pathEnv = System.getenv("PATH") ?: return emptyList()
    val sep = if (System.getProperty("os.name").startsWith("Windows", ignoreCase = true)) ";" else ":"
    return pathEnv.split(sep)
        .filter { it.isNotBlank() }
        .map { Path(it).resolve(name) }
}

internal fun startDaemonitorCored(
    binary: Path,
    socket: Path,
    database: Path,
    retentionDays: Long,
): Boolean {
    if (!CapabilityPolicy.current.backgroundRelaunch) return false
    val days = RetentionPolicy.DEFAULT.clamp(retentionDays)
    return runCatching {
        val builder = ProcessBuilder(
            binary.toAbsolutePath().toString(),
            "-socket", socket.toAbsolutePath().toString(),
            "-db", database.toAbsolutePath().toString(),
            "-retention", "${days * 24}h",
        )
        builder.redirectOutput(ProcessBuilder.Redirect.DISCARD)
        builder.redirectError(ProcessBuilder.Redirect.DISCARD)
        builder.start()
        true
    }.getOrDefault(false)
}

/**
 * Stop a running `daemonitor-cored` for [socket].
 *
 * Uses only local process command lines matching cored and the socket; peer PIDs are never used.
 */
internal fun stopDaemonitorCored(socket: Path, @Suppress("UNUSED_PARAMETER") pid: Long?): Boolean {
    if (!CapabilityPolicy.current.processTermination) return false
    var stopped = false
    val socketAbs = socket.toAbsolutePath().toString()
    ProcessHandle.allProcesses().use { processes ->
        processes.forEach { handle ->
            val executable = handle.info().command().orElse("")
            val args = handle.info().arguments().orElse(emptyArray())
            val socketArgument = args.indices.any { index ->
                args[index] == "-socket" && args.getOrNull(index + 1) == socketAbs
            }
            if (Path.of(executable.ifEmpty { "." }).fileName.toString() == daemonitorCoredBinaryName() && socketArgument) {
                handle.destroy()
                stopped = true
            }
        }
    }
    return stopped
}
