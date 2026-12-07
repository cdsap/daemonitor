package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import io.github.cdsap.daemonitor.application.ProcessLifecycleLane
import io.github.cdsap.daemonitor.application.ProcessTimelineQuery

/** A coordinate is present only for evidence observed inside the requested window. */
internal fun lifecyclePosition(timestamp: Long, query: ProcessTimelineQuery): Float? =
    if (timestamp !in query.sinceMs..query.untilMs) null
    else if (query.untilMs == query.sinceMs) 0.5f
    else ((timestamp - query.sinceMs).toDouble() / (query.untilMs - query.sinceMs)).toFloat()

@Composable
fun ProcessLifecycleScreen(state: ProcessLifecycleState, onLoad: (ProcessLifecycleFilter) -> Unit) {
    var filter by remember { mutableStateOf(ProcessLifecycleFilter()) }
    LaunchedEffect(Unit) { onLoad(filter) }
    Column(Modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("30m" to 1_800_000L, "1h" to 3_600_000L, "24h" to 86_400_000L).forEach { (label, duration) ->
                FilterChip(selected = filter.durationMs == duration, onClick = {
                    filter = filter.copy(durationMs = duration)
                    onLoad(filter)
                }, label = { Text(label) })
            }
            Button(onClick = { onLoad(filter) }, enabled = !state.loading) { Text("Refresh") }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(filter.hostId, { filter = filter.copy(hostId = it) }, label = { Text("Host ID (connected host if empty)") }, singleLine = true, modifier = Modifier.weight(1f))
            OutlinedTextField(filter.role, { filter = filter.copy(role = it) }, label = { Text("Role, e.g. GRADLE_DAEMON") }, singleLine = true, modifier = Modifier.weight(1f))
            OutlinedTextField(filter.ecosystem, { filter = filter.copy(ecosystem = it) }, label = { Text("Ecosystem, e.g. gradle") }, singleLine = true, modifier = Modifier.weight(1f))
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(filter.instanceId, { filter = filter.copy(instanceId = it) }, label = { Text("Incarnation ID") }, singleLine = true, modifier = Modifier.weight(1f))
            OutlinedTextField(filter.sessionId, { filter = filter.copy(sessionId = it) }, label = { Text("Session ID") }, singleLine = true, modifier = Modifier.weight(1f))
        }
        Text("Process observations · Unix ms · dotted spans are unknown · disappearance is detection, not exit", style = MaterialTheme.typography.bodySmall)
        when {
            state.loading -> Text("Loading process lifecycles…")
            state.error != null -> Text("Timeline unavailable: ${state.error}")
            state.timeline != null -> {
                val timeline = state.timeline
                Text("Host ${timeline.query.hostId} · ${timeline.query.sinceMs} – ${timeline.query.untilMs}", style = MaterialTheme.typography.bodySmall)
                if (timeline.lanes.isEmpty()) Text("No process incarnations observed in this window. Unobserved processes cannot be reconstructed.")
                LazyColumn(verticalArrangement = Arrangement.spacedBy(16.dp), modifier = Modifier.weight(1f).testTag("process-lifecycle-lanes")) {
                    items(timeline.lanes, key = { it.instanceId }) { lane ->
                        LifecycleLane(lane, timeline.query)
                    }
                    item { Text(timeline.limitations.joinToString(" · "), style = MaterialTheme.typography.bodySmall) }
                }
            }
        }
    }
}

@Composable
private fun LifecycleLane(lane: ProcessLifecycleLane, query: ProcessTimelineQuery) {
    val markerColor = MaterialTheme.colorScheme.primary
    val unknownColor = MaterialTheme.colorScheme.outline
    val disappearanceColor = MaterialTheme.colorScheme.error
    Column(Modifier.fillMaxWidth().testTag("lifecycle-${lane.instanceId}")) {
        Text("${lane.hostId} · PID ${lane.pid} · ${lane.role} · ${lane.ecosystem} · last recorded state: ${lane.state}")
        Text("Incarnation ${lane.instanceId}", style = MaterialTheme.typography.bodySmall)
        Canvas(Modifier.fillMaxWidth().height(28.dp)) {
            val y = size.height / 2
            val left = maxOf(lane.firstObservedMs, query.sinceMs)
            val right = minOf(lane.lastObservedMs, query.untilMs)
            if (left <= right) {
                val start = lifecyclePosition(left, query)!! * size.width
                val end = lifecyclePosition(right, query)!! * size.width
                drawLine(unknownColor, Offset(start, y), Offset(end, y), pathEffect = PathEffect.dashPathEffect(floatArrayOf(3f, 5f)))
            }
            listOf(lane.firstObservedMs, lane.lastObservedMs).distinct().forEach { timestamp ->
                lifecyclePosition(timestamp, query)?.let { drawCircle(markerColor, 4.dp.toPx(), Offset(it * size.width, y)) }
            }
            lane.events.forEach { event ->
                lifecyclePosition(event.timestampMs, query)?.let {
                    val color = if (event.eventType == "process.disappearance_detected") disappearanceColor else markerColor
                    drawLine(color, Offset(it * size.width, y - 8), Offset(it * size.width, y + 8), strokeWidth = 2f)
                }
            }
        }
        Text("OS created ${lane.createTimeMs} · first observed ${lane.firstObservedMs} · last observed ${lane.lastObservedMs}", style = MaterialTheme.typography.bodySmall)
        lane.disappearanceDetectedMs?.let { Text("Disappearance detected $it (exact exit unknown)", style = MaterialTheme.typography.bodySmall) }
        LifecycleEvidenceRows("Sessions", lane.relationships.map { "Session ${it.sessionId} · ${it.association} · ${it.ecosystem}" })
        LifecycleEvidenceRows("Events", lane.events.map { "${it.timestampMs} · ${it.eventType} · ${it.processType} · ${it.source}" })
    }
}

/** A single busy lane must not eagerly compose thousands of retained events. */
@Composable
private fun LifecycleEvidenceRows(label: String, rows: List<String>) {
    var page by remember(rows) { mutableStateOf(0) }
    val start = page * 20
    rows.drop(start).take(20).forEach { Text(it, style = MaterialTheme.typography.bodySmall) }
    if (rows.size > 20) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = { page-- }, enabled = page > 0) { Text("Previous $label") }
            Text("${start + 1}–${minOf(start + 20, rows.size)} / ${rows.size}")
            Button(onClick = { page++ }, enabled = start + 20 < rows.size) { Text("Next $label") }
        }
    }
}
