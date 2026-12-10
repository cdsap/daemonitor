package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.DiagnosticReport
import io.github.cdsap.daemonitor.application.LifecycleReport
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.HostContextSource
import io.github.cdsap.daemonitor.application.ObservationConnection
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

/**
 * [ProcessSource] that reads `/v1/processes` from `daemonitor-cored`
 * over Go core IPC.
 *
 * Live JVM heap used/committed comes from cored's jcmd/jstat probe for Gradle/Kotlin
 * daemons (see `cored/internal/heap`). Wrappers and workers stay unavailable.
 */
class GoCoreProcessSource internal constructor(
    private val client: GoCoreIpc,
) : ProcessSource, HostContextSource, ObservationConnection, AutoCloseable {
    private val connection = client as? ObservationConnection
    override val connectionId: String = connection?.connectionId ?: java.util.UUID.randomUUID().toString()
    override val isCurrent: Boolean get() = connection?.isCurrent == true
    override fun close() { (client as? AutoCloseable)?.close() }

    override fun host() = GoCoreSnapshotParser.parseHost(client.get("/v1/host"))

    override fun capabilities() = GoCoreSnapshotParser.parseCapabilities(client.get("/v1/capabilities"))

    override fun diagnostics(pid: Long, createTimeMs: Long, sinceMs: Long, untilMs: Long): DiagnosticReport {
        if (pid <= 0 || pid > Int.MAX_VALUE || createTimeMs <= 0 || sinceMs <= 0 || untilMs <= sinceMs || untilMs - sinceMs > 30 * 60 * 1000L) {
            return DiagnosticReport.Unavailable
        }
        val hostId = GoCoreSnapshotParser.parseHealth(client.get("/v1/health")).hostId
        if (hostId.isNullOrBlank()) return DiagnosticReport.Unavailable
        val query = listOf(
            "schema_version" to "1",
            "host_id" to hostId,
            "pid" to pid.toString(),
            "create_time_ms" to createTimeMs.toString(),
            "since_ms" to sinceMs.toString(),
            "until_ms" to untilMs.toString(),
            "limit" to "500",
        ).joinToString("&") { (key, value) ->
            "$key=${URLEncoder.encode(value, StandardCharsets.UTF_8)}"
        }
        return DiagnosticReport.Ready(GoCoreSnapshotParser.parseDiagnostics(client.get("/v1/diagnostics?$query")))
    }

    override fun lifecycle(pid: Long, createTimeMs: Long, sinceMs: Long, untilMs: Long): LifecycleReport =
        remoteLifecycle({ client.get(it) }, pid, createTimeMs, sinceMs, untilMs)

    override fun currentProcesses(): List<GradleProcess> {
        val body = client.get("/v1/processes")
        return GoCoreSnapshotParser.parseProcesses(body)
    }
}

/** Core sample time from health, or 0 when the core has no clock yet. */
fun remoteCoreNowMs(get: (String) -> String): Long {
    val health = runCatching { GoCoreSnapshotParser.parseHealth(get("/v1/health")) }.getOrNull() ?: return 0
    return health.processSampledAtMs.takeIf { it > 0 } ?: health.lastPersistedAtMs.takeIf { it > 0 } ?: 0
}

/** Lifecycle query shared by the local core client and a remote bridge. */
fun remoteLifecycle(
    get: (String) -> String,
    pid: Long,
    createTimeMs: Long,
    sinceMs: Long,
    untilMs: Long,
): LifecycleReport {
    val maxWindowMs = 7L * 24 * 60 * 60 * 1000
    if (pid <= 0 || pid > Int.MAX_VALUE || createTimeMs <= 0 || sinceMs < 0 || untilMs <= sinceMs || untilMs - sinceMs > maxWindowMs) {
        return LifecycleReport.Unavailable
    }
    val hostId = GoCoreSnapshotParser.parseHealth(get("/v1/health")).hostId
    if (hostId.isNullOrBlank()) return LifecycleReport.Unavailable
    val query = listOf(
        "schema_version" to "1",
        "host_id" to hostId,
        "pid" to pid.toString(),
        "create_time_ms" to createTimeMs.toString(),
        "since_ms" to sinceMs.toString(),
        "until_ms" to untilMs.toString(),
        "limit" to "500",
    ).joinToString("&") { (key, value) ->
        "$key=${URLEncoder.encode(value, StandardCharsets.UTF_8)}"
    }
    return LifecycleReport.Ready(GoCoreSnapshotParser.parseLifecycle(get("/v1/lifecycle?$query")))
}

/** Diagnose query shared by the local core client and a remote bridge. */
fun remoteDiagnostics(
    get: (String) -> String,
    pid: Long,
    createTimeMs: Long,
    sinceMs: Long,
    untilMs: Long,
): DiagnosticReport {
    if (pid <= 0 || pid > Int.MAX_VALUE || createTimeMs <= 0 || sinceMs <= 0 || untilMs <= sinceMs || untilMs - sinceMs > 30 * 60 * 1000L) {
        return DiagnosticReport.Unavailable
    }
    val hostId = GoCoreSnapshotParser.parseHealth(get("/v1/health")).hostId
    if (hostId.isNullOrBlank()) return DiagnosticReport.Unavailable
    val query = listOf(
        "schema_version" to "1",
        "host_id" to hostId,
        "pid" to pid.toString(),
        "create_time_ms" to createTimeMs.toString(),
        "since_ms" to sinceMs.toString(),
        "until_ms" to untilMs.toString(),
        "limit" to "5000",
    ).joinToString("&") { (key, value) ->
        "$key=${URLEncoder.encode(value, StandardCharsets.UTF_8)}"
    }
    return DiagnosticReport.Ready(GoCoreSnapshotParser.parseDiagnostics(get("/v1/diagnostics?$query")))
}
