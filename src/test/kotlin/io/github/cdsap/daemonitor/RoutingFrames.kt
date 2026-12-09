package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.remote.FrameExchange

internal class RoutingFrames(
    private val processes: String,
    private val health: String,
    private val lifecycle: String,
    private val diagnostics: String = """{"diagnostics":[]}""",
) : FrameExchange {
    val paths = mutableListOf<String>()

    override fun get(path: String): String {
        paths += path
        return when {
            path.startsWith("/v1/processes") -> processes
            path.startsWith("/v1/health") -> health
            path.startsWith("/v1/lifecycle") -> lifecycle
            path.startsWith("/v1/diagnostics") -> diagnostics
            else -> error("unexpected path $path")
        }
    }

    override fun close() = Unit
}
