package io.github.cdsap.daemonitor.mcp

import io.github.cdsap.daemonitor.BuildInfo
import io.github.cdsap.daemonitor.application.BazelBuildDetailsRecord
import io.github.cdsap.daemonitor.application.BuildHistoryEntry
import io.github.cdsap.daemonitor.application.DaemonitorQueryService
import io.github.cdsap.daemonitor.application.HistoryEntry
import io.github.cdsap.daemonitor.application.ObservationSessionHistoryEntry
import io.github.cdsap.daemonitor.application.ProcessSampleView
import io.github.cdsap.daemonitor.domain.Redactor
import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.BuildTool
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.json.Json
import io.github.cdsap.daemonitor.json.JsonArray
import io.github.cdsap.daemonitor.json.JsonBoolean
import io.github.cdsap.daemonitor.json.JsonNumber
import io.github.cdsap.daemonitor.json.JsonObject
import io.github.cdsap.daemonitor.json.JsonString
import io.github.cdsap.daemonitor.json.JsonValue
import io.github.cdsap.daemonitor.json.jsonArray
import io.github.cdsap.daemonitor.json.jsonNumberOrNull
import io.github.cdsap.daemonitor.json.jsonObject
import io.github.cdsap.daemonitor.json.jsonStringOrNull
import java.io.BufferedInputStream
import java.io.BufferedOutputStream
import java.io.InputStream
import java.io.OutputStream
import java.nio.charset.StandardCharsets

class DaemonitorMcpServer(
    private val queries: DaemonitorQueryService,
) {
    internal fun handle(request: JsonObject): JsonObject? {
        val id = request.values["id"]
        val method = request.string("method")
        val params = request.obj("params") ?: JsonObject(emptyMap())

        if (id == null && method == "notifications/initialized") return null

        val result = runCatching {
            when (method) {
                "initialize" -> initializeResult(params)
                "server/discover" -> discoverResult()
                "tools/list" -> toolsListResult()
                "tools/call" -> callTool(params)
                "ping" -> JsonObject(emptyMap())
                else -> throw McpError(-32601, "Unknown MCP method: $method")
            }
        }

        return result.fold(
            onSuccess = { value ->
                jsonObject(
                    "jsonrpc" to JsonString("2.0"),
                    "id" to id,
                    "result" to value,
                )
            },
            onFailure = { error ->
                val mcpError = error as? McpError ?: McpError(-32603, error.message ?: "Internal error")
                jsonObject(
                    "jsonrpc" to JsonString("2.0"),
                    "id" to id,
                    "error" to jsonObject(
                        "code" to JsonNumber(mcpError.code),
                        "message" to JsonString(mcpError.publicMessage),
                    ),
                )
            },
        )
    }

    private fun initializeResult(params: JsonObject): JsonObject =
        jsonObject(
            "protocolVersion" to JsonString(params.string("protocolVersion") ?: LATEST_PROTOCOL_VERSION),
            "capabilities" to serverCapabilities(),
            "serverInfo" to serverInfo(),
            "instructions" to JsonString(
                "Read-only access to Daemonitor's retained SQL build history and current build processes across Gradle, Bazel, Xcode, and Kotlin Toolchain.",
            ),
        )

    private fun discoverResult(): JsonObject =
        jsonObject(
            "protocolVersion" to JsonString(LATEST_PROTOCOL_VERSION),
            "capabilities" to serverCapabilities(),
            "serverInfo" to serverInfo(),
            "tools" to tools(),
        )

    private fun serverCapabilities(): JsonObject =
        jsonObject("tools" to jsonObject("listChanged" to JsonBoolean(false)))

    private fun serverInfo(): JsonObject =
        jsonObject(
            "name" to JsonString("daemonitor"),
            "version" to JsonString(BuildInfo.current.version),
        )

    private fun toolsListResult(): JsonObject = jsonObject("tools" to tools())

    private fun tools(): JsonArray = jsonArray(
        tool(
            name = "daemonitor_builds_for_process",
            description = "Find retained builds executed by a build daemon/server PID or by process text.",
            properties = jsonObject(
                "process" to jsonObject(
                    "type" to JsonString("string"),
                    "description" to JsonString(
                        "Daemon PID, daemon identity, project path, working directory, or command-line text.",
                    ),
                ),
                "limit" to limitSchema(),
                "include_metrics" to includeMetricsSchema(),
            ),
            required = jsonArray(JsonString("process")),
        ),
        tool(
            name = "daemonitor_search_history",
            description = "Search retained build history by build id, command, project, status, source, or agent.",
            properties = jsonObject(
                "query" to jsonObject(
                    "type" to JsonString("string"),
                    "description" to JsonString("Search term. Empty returns the most recent retained builds."),
                ),
                "limit" to limitSchema(),
                "include_metrics" to includeMetricsSchema(),
            ),
            required = JsonArray(emptyList()),
        ),
        tool(
            name = "daemonitor_current_processes",
            description =
                "Return the current build processes visible to Daemonitor across Gradle, Bazel, Xcode, and Kotlin Toolchain. " +
                    "Supports optional filtering by build_system, runtime, and toolchain. " +
                    "Command lines are redacted with the same policy as stored samples and the UI.",
            properties = jsonObject(
                "build_system" to jsonObject(
                    "type" to JsonString("string"),
                    "description" to JsonString("Optional build system filter: gradle, bazel, xcode, amper, or unknown."),
                ),
                "runtime" to jsonObject(
                    "type" to JsonString("string"),
                    "description" to JsonString("Optional runtime filter: jvm, native, or unknown."),
                ),
                "toolchain" to jsonObject(
                    "type" to JsonString("string"),
                    "description" to JsonString("Optional toolchain filter: java, kotlin, swift, clang, cpp, go, rust, or unknown."),
                ),
            ),
            required = JsonArray(emptyList()),
        ),
    )

    private fun tool(
        name: String,
        description: String,
        properties: JsonObject,
        required: JsonArray,
    ): JsonObject = jsonObject(
        "name" to JsonString(name),
        "description" to JsonString(description),
        "inputSchema" to jsonObject(
            "type" to JsonString("object"),
            "properties" to properties,
            "required" to required,
            "additionalProperties" to JsonBoolean(false),
        ),
        "annotations" to jsonObject(
            "readOnlyHint" to JsonBoolean(true),
            "destructiveHint" to JsonBoolean(false),
        ),
    )

    private fun limitSchema(): JsonObject = jsonObject(
        "type" to JsonString("integer"),
        "description" to JsonString("Maximum number of rows to return, capped at 200 (or 20 when include_metrics is true)."),
        "minimum" to JsonNumber(1),
        "maximum" to JsonNumber(200),
    )

    private fun includeMetricsSchema(): JsonObject = jsonObject(
        "type" to JsonString("boolean"),
        "description" to JsonString("Include rich Bazel BEP telemetry details (memory, timing, actions, workers, tests) when available. Requires limit <= 20."),
    )

    private fun callTool(params: JsonObject): JsonObject {
        val name = params.string("name") ?: throw McpError(-32602, "Missing tool name")
        val arguments = params.obj("arguments") ?: JsonObject(emptyMap())
        val payload = when (name) {
            "daemonitor_builds_for_process" -> buildsForProcess(arguments)
            "daemonitor_search_history" -> searchHistory(arguments)
            "daemonitor_current_processes" -> currentProcesses(arguments)
            else -> throw McpError(-32602, "Unknown Daemonitor tool: $name")
        }
        return toolText(payload.stringify())
    }

    private fun buildsForProcess(arguments: JsonObject): JsonObject {
        val process = arguments.string("process")?.trim()
            ?: throw McpError(-32602, "Missing required argument: process")
        if (process.isEmpty()) throw McpError(-32602, "Process argument cannot be empty")
        val includeMetrics = arguments.boolean("include_metrics") == true
        val limit = arguments.long("limit").coerceLimit(includeMetrics)

        val result = queries.buildsForProcess(process, limit)
        val detailsById = if (includeMetrics) {
            queries.bazelBuildDetails(result.matchedBuilds.filter { it.tool == BuildTool.BAZEL }.map { it.buildId })
        } else {
            emptyMap()
        }
        return jsonObject(
            "process" to JsonString(result.process),
            "matchedBuilds" to JsonArray(result.matchedBuilds.map { it.toJson(detailsById[it.buildId]) }),
            "matchedProcessSamples" to JsonArray(result.matchedProcessSamples.map { it.toJson() }),
        )
    }

    private fun searchHistory(arguments: JsonObject): JsonObject {
        val query = arguments.string("query").orEmpty()
        val includeMetrics = arguments.boolean("include_metrics") == true
        val limit = arguments.long("limit").coerceLimit(includeMetrics)
        val history = queries.searchHistory(query, limit)
        val detailsById = if (includeMetrics) {
            queries.bazelBuildDetails(
                history.filterIsInstance<BuildHistoryEntry>()
                    .map { it.build }
                    .filter { it.tool == BuildTool.BAZEL }
                    .map { it.buildId },
            )
        } else {
            emptyMap()
        }
        return jsonObject(
            "query" to JsonString(query),
            "history" to JsonArray(history.map { it.toJson(detailsById) }),
            // Keep the original field for clients that only understand build history.
            "builds" to JsonArray(
                history.filterIsInstance<BuildHistoryEntry>().map { it.build.toJson(detailsById[it.build.buildId]) },
            ),
            "observationSessions" to JsonArray(
                history.filterIsInstance<ObservationSessionHistoryEntry>().map { it.toJson() },
            ),
        )
    }

    private fun currentProcesses(arguments: JsonObject): JsonObject {
        val bsFilter = arguments.string("build_system")?.takeIf { it.isNotBlank() }?.let { raw ->
            io.github.cdsap.daemonitor.domain.model.BuildSystem.parse(raw)
                ?: throw McpError(-32602, "Invalid build_system filter: $raw")
        }
        val rtFilter = arguments.string("runtime")?.takeIf { it.isNotBlank() }?.let { raw ->
            io.github.cdsap.daemonitor.domain.model.ProcessRuntime.parse(raw)
                ?: throw McpError(-32602, "Invalid runtime filter: $raw")
        }
        val tcFilter = arguments.string("toolchain")?.takeIf { it.isNotBlank() }?.let { raw ->
            io.github.cdsap.daemonitor.domain.model.Toolchain.parse(raw)
                ?: throw McpError(-32602, "Invalid toolchain filter: $raw")
        }
        val processes = queries.currentProcesses().filter { p ->
            (bsFilter == null || p.buildSystem == bsFilter) &&
                (rtFilter == null || p.runtime == rtFilter) &&
                (tcFilter == null || p.toolchain == tcFilter)
        }
        return jsonObject(
            "processes" to JsonArray(processes.map { it.toJson() }),
        )
    }

    private fun toolText(text: String): JsonObject =
        jsonObject(
            "content" to jsonArray(
                jsonObject(
                    "type" to JsonString("text"),
                    "text" to JsonString(text),
                ),
            ),
            "isError" to JsonBoolean(false),
        )

    private fun Long?.coerceLimit(includeMetrics: Boolean = false): Int {
        if (includeMetrics) {
            if (this != null && this > MAX_INCLUDE_METRICS_LIMIT) {
                throw McpError(-32602, "include_metrics requires limit <= $MAX_INCLUDE_METRICS_LIMIT")
            }
            return (this ?: MAX_INCLUDE_METRICS_LIMIT).coerceIn(1, MAX_INCLUDE_METRICS_LIMIT).toInt()
        }
        return (this ?: DEFAULT_LIMIT).coerceIn(1, MAX_LIMIT).toInt()
    }

    private fun Build.toJson(details: BazelBuildDetailsRecord? = null): JsonObject = jsonObject(
        "kind" to JsonString("build"),
        "buildId" to JsonString(buildId),
        "daemonPid" to JsonNumber(daemonPid),
        "daemonIdentity" to jsonStringOrNull(daemonIdentity),
        "daemonIdentityConfidence" to JsonString(daemonIdentityConfidence.name),
        "commandLine" to jsonStringOrNull(commandLine),
        "workingDirectory" to jsonStringOrNull(workingDirectory),
        "projectPath" to jsonStringOrNull(projectPath),
        "startTimeMs" to JsonNumber(startTimeMs),
        "endTimeMs" to jsonNumberOrNull(endTimeMs),
        "durationSeconds" to jsonNumberOrNull(durationSeconds),
        "peakMemoryMb" to jsonNumberOrNull(peakMemoryMb),
        "avgMemoryMb" to jsonNumberOrNull(avgMemoryMb),
        "peakCpuPercent" to jsonNumberOrNull(peakCpuPercent),
        "inferredSource" to JsonString(inferredSource.name),
        "finalStatus" to JsonString(finalStatus.name),
        "logSnippet" to jsonStringOrNull(logSnippet),
        "agent" to jsonStringOrNull(agent),
        "agentProvider" to jsonStringOrNull(agentProvider),
        "bazelDetails" to details?.toJson(),
    )

    private fun BazelBuildDetailsRecord.toJson(): JsonObject = jsonObject(
        "schemaVersion" to JsonNumber(schemaVersion),
        "bazelVersion" to jsonStringOrNull(bazelVersion),
        "sourceFormat" to JsonString(sourceFormat),
        "collectionState" to JsonString(collectionState),
        "updatedAtMs" to JsonNumber(updatedAtMs),
        "metrics" to runCatching { Json.parse(metricsJson) }.getOrElse { JsonObject(emptyMap()) },
    )

    private fun HistoryEntry.toJson(detailsById: Map<String, BazelBuildDetailsRecord> = emptyMap()): JsonObject = when (this) {
        is BuildHistoryEntry -> build.toJson(detailsById[build.buildId])
        is ObservationSessionHistoryEntry -> toJson()
    }

    private fun ObservationSessionHistoryEntry.toJson(): JsonObject = jsonObject(
        "kind" to JsonString("observationSession"),
        "name" to JsonString(name),
        "hostId" to JsonString(hostId),
        "association" to JsonString(association),
        "openedAtMs" to JsonNumber(startTimeMs),
        "closedAtMs" to jsonNumberOrNull(endTimeMs),
        "peakRssMb" to jsonNumberOrNull(peakRssMb),
        "totalPeakRssMb" to jsonNumberOrNull(peakRssMb),
        "builds" to jsonObject(
            "count" to JsonNumber(buildCount),
            "successCount" to JsonNumber(successCount),
            "failureCount" to JsonNumber(failureCount),
        ),
        "processes" to JsonArray(processes.map { process ->
            jsonObject(
                "hostId" to JsonString(process.hostId),
                "pid" to JsonNumber(process.pid),
                "startTimeMs" to JsonNumber(process.startTimeMs),
                "processType" to JsonString(process.processType),
                "sampleCount" to JsonNumber(process.sampleCount),
                "firstRssMb" to JsonNumber(process.firstRssMb),
                "peakRssMb" to JsonNumber(process.peakRssMb),
                "lastRssMb" to JsonNumber(process.lastRssMb),
                "deltaRssMb" to JsonNumber(process.deltaRssMb),
                "association" to JsonString(process.association),
            )
        }),
    )

    private fun ProcessSampleView.toJson(): JsonObject = jsonObject(
        "timestampMs" to JsonNumber(timestampMs),
        "pid" to JsonNumber(pid),
        "parentPid" to JsonNumber(parentPid),
        "processType" to JsonString(processType.name),
        "commandLine" to JsonString(commandLine),
        "workingDirectory" to jsonStringOrNull(workingDirectory),
        "projectPath" to jsonStringOrNull(projectPath),
        "cpuPercent" to jsonNumberOrNull(cpuPercent),
        "rssMemoryMb" to JsonNumber(rssMemoryMb),
        "maxHeapMb" to jsonNumberOrNull(maxHeapMb),
        "heapUsedMb" to jsonNumberOrNull(heapUsedMb.takeIf { heapAvailable }),
        "heapCommittedMb" to jsonNumberOrNull(heapCommittedMb.takeIf { heapAvailable }),
        "heapMaxMb" to jsonNumberOrNull(heapMaxMb.takeIf { heapAvailable }),
        "heapSampledAtMs" to jsonNumberOrNull(heapSampledAtMs),
        "heapAvailable" to JsonBoolean(heapAvailable),
        "startTimeMs" to JsonNumber(startTimeMs),
        "jit" to jit?.let { jsonObject(
            "compiledCount" to jsonNumberOrNull(it.compiledCount),
            "failedCount" to jsonNumberOrNull(it.failedCount),
            "invalidCount" to jsonNumberOrNull(it.invalidCount),
            "compilationTimeSeconds" to jsonNumberOrNull(it.compilationTimeSeconds),
        ) },
        "classes" to classes?.let { jsonObject(
            "loaded" to jsonNumberOrNull(it.loaded),
            "unloadedTotal" to jsonNumberOrNull(it.unloadedTotal),
            "loadedTotal" to jsonNumberOrNull(it.loadedTotal),
            "timeSeconds" to jsonNumberOrNull(it.timeSeconds),
        ) },
        "youngGcTimeSeconds" to jsonNumberOrNull(youngGcTimeSeconds),
        "fullGcTimeSeconds" to jsonNumberOrNull(fullGcTimeSeconds),
        "concurrentGcTimeSeconds" to jsonNumberOrNull(concurrentGcTimeSeconds),
        "totalGcTimeSeconds" to jsonNumberOrNull(totalGcTimeSeconds),
        "status" to JsonString(status),
    )

    private fun GradleProcess.toJson(): JsonObject {
        val live = liveHeap
        val available = live?.available == true
        return jsonObject(
            "pid" to JsonNumber(pid),
            "parentPid" to JsonNumber(parentPid),
            "processType" to JsonString(type.name),
            "build_system" to JsonString(buildSystem.name),
            "runtime" to JsonString(runtime.name),
            "toolchain" to JsonString(toolchain.name),
            // Defense-in-depth: ProcessSource may return pre-redacted snapshots, but MCP
            // exposure must always apply Redactor before shipping argv to clients (issue #181).
            "commandLine" to JsonString(Redactor.redactCommandLine(commandLine)),
            "workingDirectory" to jsonStringOrNull(workingDirectory),
            "projectPath" to jsonStringOrNull(projectPath),
            "cpuPercent" to jsonNumberOrNull(cpuPercent),
            "rssMemoryMb" to JsonNumber(rssMemoryMb),
            "maxHeapMb" to jsonNumberOrNull(maxHeapMb),
            "minHeapMb" to jsonNumberOrNull(minHeapMb),
            "heapUsedMb" to jsonNumberOrNull(live?.usedMb.takeIf { available }),
            "heapCommittedMb" to jsonNumberOrNull(live?.committedMb.takeIf { available }),
            "heapMaxMb" to jsonNumberOrNull(live?.maxMb.takeIf { available }),
            "heapSampledAtMs" to jsonNumberOrNull(live?.sampledAtMs),
            "heapAvailable" to JsonBoolean(available),
            "gc" to jsonStringOrNull(gc),
            "startTimeMs" to JsonNumber(startTimeMs),
            "status" to JsonString(status),
            "automated" to JsonBoolean(automated),
        )
    }

    private class McpError(val code: Int, val publicMessage: String) : RuntimeException(publicMessage)

    companion object {
        private const val LATEST_PROTOCOL_VERSION = "2026-07-28"
        private const val DEFAULT_LIMIT = 50L
        private const val MAX_LIMIT = 200L
        private const val MAX_INCLUDE_METRICS_LIMIT = 20L
    }
}

internal class McpMessageStream(
    input: InputStream,
    output: OutputStream,
) {
    private val input = BufferedInputStream(input)
    private val output = BufferedOutputStream(output)

    fun serve(server: DaemonitorMcpServer) {
        while (true) {
            val message = readMessage() ?: return
            val parsed = try {
                Json.parse(message)
            } catch (error: IllegalArgumentException) {
                writeMessage(responseError(null, -32700, "Parse error: ${error.message}"))
                continue
            } catch (error: IllegalStateException) {
                writeMessage(responseError(null, -32700, "Parse error: ${error.message}"))
                continue
            }
            val request = parsed as? JsonObject
            if (request == null) {
                writeMessage(responseError(null, -32600, "MCP request must be a JSON object"))
                continue
            }
            server.handle(request)?.let { writeMessage(it.stringify()) }
        }
    }

    private fun readMessage(): String? {
        val firstLine = readAsciiLine() ?: return null
        if (firstLine.startsWith("Content-Length:", ignoreCase = true)) {
            var contentLength = firstLine.substringAfter(':').trim().toInt()
            while (true) {
                val line = readAsciiLine() ?: return null
                if (line.isEmpty()) break
                if (line.startsWith("Content-Length:", ignoreCase = true)) {
                    contentLength = line.substringAfter(':').trim().toInt()
                }
            }
            return input.readNBytes(contentLength).toString(StandardCharsets.UTF_8)
        }
        return firstLine
    }

    private fun writeMessage(json: String) {
        val bytes = json.toByteArray(StandardCharsets.UTF_8)
        output.write("Content-Length: ${bytes.size}\r\n\r\n".toByteArray(StandardCharsets.US_ASCII))
        output.write(bytes)
        output.flush()
    }

    private fun readAsciiLine(): String? {
        val bytes = mutableListOf<Byte>()
        while (true) {
            val next = input.read()
            if (next == -1) return if (bytes.isEmpty()) null else bytes.toByteArray().toString(StandardCharsets.US_ASCII)
            if (next == '\n'.code) {
                if (bytes.lastOrNull() == '\r'.code.toByte()) bytes.removeAt(bytes.lastIndex)
                return bytes.toByteArray().toString(StandardCharsets.US_ASCII)
            }
            bytes += next.toByte()
        }
    }

    private fun responseError(id: JsonValue?, code: Int, message: String): String =
        jsonObject(
            "jsonrpc" to JsonString("2.0"),
            "id" to id,
            "error" to jsonObject(
                "code" to JsonNumber(code),
                "message" to JsonString(message),
            ),
        ).stringify()
}
