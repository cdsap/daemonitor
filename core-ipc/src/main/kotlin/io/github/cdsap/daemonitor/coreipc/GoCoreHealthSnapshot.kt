package io.github.cdsap.daemonitor.coreipc

internal data class GoCoreHealthSnapshot(
    val databasePath: String?,
    val retentionMs: Long?,
    val pid: Long?,
    val hostId: String? = null,
    val coreInstanceId: String? = null,
    val storageId: String? = null,
    val processSampledAtMs: Long = 0,
    val lastPersistedAtMs: Long = 0,
    val version: String? = null,
) {
    val identity: CoreIdentity?
        get() = if (hostId.isNullOrBlank() || coreInstanceId.isNullOrBlank() || storageId.isNullOrBlank()) null
        else CoreIdentity(hostId, coreInstanceId, storageId)
}

internal data class CoreIdentity(val hostId: String, val instanceId: String, val storageId: String)
