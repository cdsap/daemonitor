package io.github.cdsap.daemonitor.infrastructure.telemetry

import io.github.cdsap.daemonitor.domain.model.BuildSessionProcess
import io.github.cdsap.daemonitor.domain.model.BuildSessionRole
import io.github.cdsap.daemonitor.domain.model.BuildSessionSummary
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonObject

/** Keep missing counters nullable; never reconstruct totals by adding process peaks. */
object BuildSessionSummaryParser {
    fun parse(json: String?, sessionId: String): BuildSessionSummary? {
        val raw = json?.let { runCatching { Json.parse(it) as? JsonObject }.getOrNull() } ?: return null
        if (raw.string("session_id") != sessionId || raw.string("schema_version") != "daemonitor.observation.v1") return null
        val processes = raw.array("processes")?.values?.filterIsInstance<JsonObject>()?.mapNotNull { p ->
            BuildSessionProcess(
                pid = p.long("pid") ?: return@mapNotNull null,
                startTimeMs = p.long("start_time_ms"),
                type = p.string("type") ?: "unknown",
                association = p.string("association") ?: "unknown",
                sampleCount = p.long("sample_count"),
                peakRssMb = p.long("peak_rss_mb"),
                peakFootprintBytes = p.long("peak_footprint_bytes"),
                cpuSeconds = p.number("cpu_seconds"),
                diskReadBytes = p.long("disk_read_bytes"),
                diskWriteBytes = p.long("disk_write_bytes"),
                notes = p.string("notes"),
            )
        }
        val count = raw.long("observed_process_count") ?: processes?.size?.toLong()
        return BuildSessionSummary(
            sessionId = sessionId,
            observedProcessCount = count,
            maxParallelism = raw.long("max_parallelism") ?: 0L.takeIf { count == 0L },
            peakRssMb = raw.long("total_peak_rss_mb"),
            peakFootprintBytes = raw.long("total_peak_footprint_bytes"),
            cpuSeconds = raw.number("total_cpu_seconds"),
            diskReadBytes = raw.long("total_disk_read_bytes"),
            diskWriteBytes = raw.long("total_disk_write_bytes"),
            concurrentOverlap = raw.boolean("concurrent_overlap") ?: false,
            processes = processes.orEmpty(),
            roles = raw.array("roles")?.values?.filterIsInstance<JsonObject>()?.map { r ->
                BuildSessionRole(
                    role = r.string("role") ?: "unknown",
                    observedProcesses = r.long("observed_processes"),
                    maxParallelism = r.long("max_parallelism"),
                    peakRssMb = r.long("peak_rss_mb"),
                    peakFootprintBytes = r.long("peak_footprint_bytes"),
                    cpuSeconds = r.number("total_cpu_seconds"),
                    diskReadBytes = r.long("disk_read_bytes"),
                    diskWriteBytes = r.long("disk_write_bytes"),
                )
            }.orEmpty(),
        )
    }
}
