package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.ObservationConnection
import java.util.UUID

/** Never rebind an adapter (or its log offsets/caches) to a different peer. */
internal class BoundGoCoreIpc(
    private val delegate: GoCoreIpc,
    private val identity: CoreIdentity?,
    private val storageStillShared: () -> Boolean = { true },
) : GoCoreIpc, ObservationConnection, AutoCloseable {
    override val connectionId = UUID.randomUUID().toString()
    @Volatile private var valid = identity != null
    override val isCurrent: Boolean get() = valid

    private fun verify() {
        if (!valid) throw GoCoreUnavailableException("Core connection invalid; reconnect to a core with identity support")
        val current = runCatching { GoCoreSnapshotParser.parseHealth(delegate.get("/v1/health")).identity }.getOrNull()
        if (current != identity || !storageStillShared()) {
            valid = false
            throw GoCoreUnavailableException("Core identity changed or unavailable; reconnect required")
        }
        if (!valid) throw GoCoreUnavailableException("Core connection closed")
    }

    override fun get(path: String): String {
        verify()
        val result = delegate.get(path)
        verify()
        return result
    }

    override fun close() { valid = false }
}
