package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.ProcessLifecycleLane
import io.github.cdsap.daemonitor.application.ProcessTimeline
import io.github.cdsap.daemonitor.application.ProcessTimelineQuery
import io.github.cdsap.daemonitor.application.ProcessTimelineRelationship
import io.github.cdsap.daemonitor.application.ProcessTimelineEvent
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonObject
import io.github.cdsap.daemonitor.json.JsonString
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

internal fun readTimeline(client: GoCoreIpc, query: ProcessTimelineQuery): ProcessTimeline {
    query.validate()
    val host = query.hostId.ifBlank {
        val health = Json.parse(client.get("/v1/health")) as JsonObject
        requireNotNull(health.string("host_id")) { "Core host identity unavailable" }
    }
    require(host.isNotBlank()) { "Core host identity unavailable" }
    val q = query.copy(hostId = host)
    q.validate()
    val parameters = linkedMapOf(
        "schema_version" to "1", "host_id" to host,
        "since_ms" to q.sinceMs.toString(), "until_ms" to q.untilMs.toString(), "limit" to q.limit.toString(),
    )
    listOf("instance_id" to q.instanceId, "session_id" to q.sessionId, "role" to q.role, "ecosystem" to q.ecosystem)
        .filter { it.second.isNotEmpty() }.forEach { (key, value) -> parameters[key] = value }
    val path = parameters.entries.joinToString("&") { (key, value) ->
        "$key=${URLEncoder.encode(value, StandardCharsets.UTF_8)}"
    }
    val result = parseTimeline(client.get("/v1/processes/timeline?$path"))
    require(result.query == q) { "Timeline response query differs from request" }
    return result
}

internal fun parseTimeline(body: String): ProcessTimeline {
    val root = Json.parse(body) as JsonObject
    require(root.long("schema_version") == 1L) { "Unsupported timeline schema" }
    val q = requireNotNull(root.obj("query"))
    require(q.long("schema_version") == 1L)
    val query = ProcessTimelineQuery(
        hostId = q.requiredString("host_id"), sinceMs = q.requiredLong("since_ms"), untilMs = q.requiredLong("until_ms"),
        limit = Math.toIntExact(q.requiredLong("limit")), instanceId = q.string("instance_id").orEmpty(),
        sessionId = q.string("session_id").orEmpty(), role = q.string("role").orEmpty(), ecosystem = q.string("ecosystem").orEmpty(),
    )
    query.validate()
    require(query.hostId.isNotBlank())
    var records = 0
    val lanes = requireNotNull(root.array("lanes")).values.map { value ->
        val lane = value as JsonObject
        val host = lane.requiredString("host_id")
        val pid = lane.requiredLong("pid")
        val created = lane.requiredLong("create_time_ms")
        val id = lane.requiredString("instance_id")
        require(host == query.hostId && pid > 0 && created > 0 && id == "$host:$pid:$created") { "Mixed timeline identity" }
        val relationships = requireNotNull(lane.array("relationships")).values.map { item ->
            val r = item as JsonObject
            ProcessTimelineRelationship(r.requiredString("session_id"), r.requiredString("ecosystem"), r.requiredString("association"))
        }
        val events = requireNotNull(lane.array("events")).values.map { item ->
            val e = item as JsonObject
            require(e.string("process_instance_id") == id && e.long("pid") == pid)
            ProcessTimelineEvent(
                e.requiredLong("timestamp_ms"), e.requiredString("event_type"), e.requiredLong("schema_version"),
                id, pid, e.requiredString("process_type"), e.requiredString("source"),
            )
        }
        records += 1 + relationships.size + events.size
        require(records <= query.limit) { "Timeline response exceeds record bound" }
        ProcessLifecycleLane(
            id, host, pid, created, lane.requiredString("role"), lane.requiredString("ecosystem"),
            lane.requiredLong("first_observed_ms"), lane.requiredLong("last_observed_ms"), lane.long("disappearance_detected_ms"),
            lane.requiredString("state"), relationships, events,
        )
    }
    require(lanes.map { it.instanceId }.distinct().size == lanes.size)
    return ProcessTimeline(query, lanes, requireNotNull(root.array("limitations")).values.map { (it as JsonString).value })
}

private fun JsonObject.requiredString(key: String) = requireNotNull(string(key)) { "Missing timeline $key" }
private fun JsonObject.requiredLong(key: String) = requireNotNull(long(key)) { "Missing timeline $key" }
