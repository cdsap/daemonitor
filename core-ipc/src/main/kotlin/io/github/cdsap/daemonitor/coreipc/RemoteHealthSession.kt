package io.github.cdsap.daemonitor.coreipc

/** Pins one remote core for a browse. A different product version or a later identity is refused. */
class RemoteHealthSession(private val clientVersion: String) {
    private var identity: CoreIdentity? = null

    fun accept(healthJson: String): String? = synchronized(this) {
        val health = runCatching { GoCoreSnapshotParser.parseHealth(healthJson) }.getOrNull()
            ?: return "core health is unavailable"
        val remote = health.version?.trim().orEmpty()
        val client = clientVersion.trim()
        if (remote.isNotEmpty() && client.isNotEmpty() && remote != client) {
            return "core version $remote does not match client $client"
        }
        val current = health.identity ?: return "core health has no identity"
        val pinned = identity
        if (pinned == null) {
            identity = current
            return null
        }
        if (current != pinned) {
            return "Core identity changed or unavailable; reconnect required"
        }
        return null
    }
}
