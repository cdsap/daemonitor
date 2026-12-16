package io.github.cdsap.daemonitor.distribution

import io.github.cdsap.daemonitor.BuildInfo

/** Immutable build-channel policy. Settings and launch arguments cannot enable Store capabilities. */
data class CapabilityPolicy(val channel: DistributionChannel) {
    val jvmDiagnostics: Boolean get() = channel == DistributionChannel.DIRECT
    val processTermination: Boolean get() = channel == DistributionChannel.DIRECT
    val externalCommands: Boolean get() = channel == DistributionChannel.DIRECT
    val ssh: Boolean get() = channel == DistributionChannel.DIRECT
    val localMcpHttp: Boolean get() = channel == DistributionChannel.APP_STORE || mcp
    val mcp: Boolean get() = channel == DistributionChannel.DIRECT
    val backgroundRelaunch: Boolean get() = channel == DistributionChannel.DIRECT
    val githubUpdater: Boolean get() = channel.usesGitHubUpdater

    fun requireAllowed(allowed: Boolean) = check(allowed) { UNAVAILABLE_REASON }

    companion object {
        const val UNAVAILABLE_REASON = "Unavailable in the Mac App Store build (read-only monitoring)"
        val current: CapabilityPolicy get() = CapabilityPolicy(BuildInfo.current.distribution)
    }
}
