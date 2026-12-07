package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.application.DaemonBuildSource
import io.github.cdsap.daemonitor.application.MonitoringMode
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.platform.AppDirectories
import java.nio.file.Path

/** Result of wiring optional `--core-socket` sources into CoreContainer / AppContainer. */
data class GoCoreWiring(
    val processSource: ProcessSource? = null,
    val logSource: DaemonLogSource? = null,
    val daemonBuildSource: DaemonBuildSource? = null,
    val mode: MonitoringMode = MonitoringMode.Local,
    /** Human-readable stderr/log line when Go core is active; null when JVM collector is used. */
    val banner: String? = null,
)

/**
 * Bind sources to one peer incarnation. Local SQL access requires a verified storage identity.
 */
fun wireGoCore(
    coreSocket: Path?,
    databasePath: Path,
    @Suppress("UNUSED_PARAMETER") defaultDatabase: Path = AppDirectories.system.databasePath,
    fetch: (Path, String) -> String = ::unixHttpGet,
    transport: CoreTransport = CoreTransport.UNKNOWN,
): GoCoreWiring {
    if (coreSocket == null) return GoCoreWiring()
    val raw = GoCoreClient(coreSocket, fetch)
    val health = runCatching { GoCoreSnapshotParser.parseHealth(raw.get("/v1/health")) }.getOrNull()
    val owns = coreOwnsDatabase(databasePath, transport, health)
    val client = BoundGoCoreIpc(raw, health?.identity) { !owns || coreOwnsDatabase(databasePath, transport, health) }
    return GoCoreWiring(
        processSource = GoCoreProcessSource(client),
        logSource = GoCoreDaemonLogSource(client),
        daemonBuildSource = GoCoreBuildSource(client),
        mode = if (owns) {
            MonitoringMode.SharedCoreOwnedPersistence
        } else {
            MonitoringMode.HttpReadOnly(GoCoreBuildSource(client))
        },
        banner = if (health?.identity == null) {
            "Go core identity unavailable at $coreSocket; upgrade daemonitor-cored or use --jvm-collector; observation disabled"
        } else if (owns) {
            "Reading live processes/logs from Go core at $coreSocket " +
                "(shared DB $databasePath — core owns sample/build writes)"
        } else {
            "Reading processes, daemon logs, and builds from Go core at $coreSocket " +
                "(HTTP only; shared storage unverified; no local import or process control)"
        },
    )
}
