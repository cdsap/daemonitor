package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.ProcessTimelineSource
import io.github.cdsap.daemonitor.application.ProcessTimelineQuery
import io.github.cdsap.daemonitor.application.HostContextSource
import io.github.cdsap.daemonitor.application.ObservationConnection
import io.github.cdsap.daemonitor.domain.model.GradleProcess

/**
 * [ProcessSource] that reads `/v1/processes` from `daemonitor-cored`
 * over Go core IPC.
 *
 * Live JVM heap used/committed comes from cored's jcmd/jstat probe for Gradle/Kotlin
 * daemons (see `cored/internal/heap`). Wrappers and workers stay unavailable.
 */
class GoCoreProcessSource internal constructor(
    private val client: GoCoreIpc,
) : ProcessSource, HostContextSource, ProcessTimelineSource, ObservationConnection, AutoCloseable {
    override fun timeline(query: ProcessTimelineQuery) = readTimeline(client, query)
    private val connection = client as? ObservationConnection
    override val connectionId: String = connection?.connectionId ?: java.util.UUID.randomUUID().toString()
    override val isCurrent: Boolean get() = connection?.isCurrent == true
    override fun close() { (client as? AutoCloseable)?.close() }

    override fun host() = GoCoreSnapshotParser.parseHost(client.get("/v1/host"))

    override fun capabilities() = GoCoreSnapshotParser.parseCapabilities(client.get("/v1/capabilities"))

    override fun currentProcesses(): List<GradleProcess> {
        val body = client.get("/v1/processes")
        return GoCoreSnapshotParser.parseProcesses(body)
    }
}
