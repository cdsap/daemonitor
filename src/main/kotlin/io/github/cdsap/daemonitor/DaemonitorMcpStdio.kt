package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.application.DefaultDaemonitorQueryService
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.application.ProcessSampleQuery
import io.github.cdsap.daemonitor.collect.ProcessCollector
import io.github.cdsap.daemonitor.mcp.DaemonitorMcpServer
import io.github.cdsap.daemonitor.mcp.McpMessageStream
import io.github.cdsap.daemonitor.persistence.BuildRepository
import io.github.cdsap.daemonitor.store.WatcherDatabase
import java.io.InputStream
import java.io.OutputStream

/** Stdio composition root for `--mcp` mode. */
object DaemonitorMcpStdio {
    fun run(
        database: WatcherDatabase? = null,
        processSource: ProcessSource? = null,
        input: InputStream = System.`in`,
        output: OutputStream = System.out,
    ) {
        val policy = CapabilityPolicy.current
        policy.requireAllowed(policy.mcp)
        val source = processSource ?: ProcessCollector()
        try {
            (database ?: WatcherDatabase.open()).use { db ->
                val builds: BuildRepository = db
                val samples: ProcessSampleQuery = db
                val server = DaemonitorMcpServer(
                    DefaultDaemonitorQueryService(
                        builds = builds,
                        samples = samples,
                        processSource = source,
                        history = db,
                        bazelDetails = db,
                    ),
                )
                McpMessageStream(input, output).serve(server)
            }
        } finally {
            if (processSource == null) (source as? AutoCloseable)?.close()
        }
    }
}
