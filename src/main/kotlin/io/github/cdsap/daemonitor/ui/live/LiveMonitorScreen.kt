package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.VerticalScrollbar
import androidx.compose.foundation.background
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.rememberScrollbarAdapter
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.TrendingUp
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Memory
import androidx.compose.material.icons.filled.Storage
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import kotlinx.coroutines.launch
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import java.util.Locale
import io.github.cdsap.daemonitor.domain.LiveMetricLabels
import io.github.cdsap.daemonitor.domain.displayLabel
import io.github.cdsap.daemonitor.domain.displayProjectLabel
import io.github.cdsap.daemonitor.domain.formatBytes
import io.github.cdsap.daemonitor.domain.formatUptime
import io.github.cdsap.daemonitor.domain.model.BuildSystem
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.JvmMemoryPool
import io.github.cdsap.daemonitor.domain.model.JvmRawValue
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Toolchain
import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.HostContext
import io.github.cdsap.daemonitor.application.MetricCapability
import io.github.cdsap.daemonitor.application.LifecycleSegmentKind
import io.github.cdsap.daemonitor.application.LifecycleSnapshot
import io.github.cdsap.daemonitor.application.ProcessDiagnostic
import io.github.cdsap.daemonitor.application.lifecycleLaneSegments
import io.github.cdsap.daemonitor.application.lifecycleLaneWeights
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import io.github.cdsap.daemonitor.ui.common.LocalAccentColors
import io.github.cdsap.daemonitor.ui.common.AutomatedBadge
import io.github.cdsap.daemonitor.ui.common.Badges
import io.github.cdsap.daemonitor.ui.common.Cell
import io.github.cdsap.daemonitor.ui.common.CellSlot
import io.github.cdsap.daemonitor.ui.common.Col
import io.github.cdsap.daemonitor.ui.common.ConcurrentBadge
import io.github.cdsap.daemonitor.ui.common.EmptyState
import io.github.cdsap.daemonitor.ui.common.LogView
import io.github.cdsap.daemonitor.ui.common.MemoryBadge
import io.github.cdsap.daemonitor.ui.common.PrivacyNotice
import io.github.cdsap.daemonitor.ui.common.Radius
import io.github.cdsap.daemonitor.ui.common.ProcessTypeIcon
import io.github.cdsap.daemonitor.ui.common.SectionCard
import io.github.cdsap.daemonitor.ui.common.ScreenHeader
import io.github.cdsap.daemonitor.ui.common.Space
import io.github.cdsap.daemonitor.ui.common.StatTile
import io.github.cdsap.daemonitor.ui.common.TableHeader
import io.github.cdsap.daemonitor.ui.common.cycleIndex
import io.github.cdsap.daemonitor.ui.common.horizontalScrollbarStyle
import io.github.cdsap.daemonitor.ui.common.DetailRow as SharedDetailRow
import io.github.cdsap.daemonitor.ui.settings.LocalJvmAccess
import io.github.cdsap.daemonitor.ui.settings.GradleAccess
import io.github.cdsap.daemonitor.PARALLEL_HEAP_REASON
import io.github.cdsap.daemonitor.ui.common.DetailSection

private val WIDE_TABLE_MIN_WIDTH = 920.dp
private val VIEW_MODE_OPTIONS = listOf("Flat" to false, "Grouped" to true)
private val RECENT_BUILD_TIME_FMT = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm").withZone(ZoneId.systemDefault())

private val MIXED_COLS = listOf(
    Col("Type", 2.25f),
    Col("Runtime", 0.85f),
    Col("Project", 1.3f),
    Col("PID", 0.8f, end = true),
    Col("RSS", 0.95f, end = true),
    Col("CPU", 0.65f, end = true),
    Col("Threads", 0.8f, end = true),
    Col("Uptime", 0.95f, end = true),
    Col("Flags", 1.15f),
)

private val NATIVE_COLS = listOf(
    Col("Type", 2.25f),
    Col("Project", 1.25f),
    Col("PID", 0.8f, end = true),
    Col("RSS", 0.95f, end = true),
    Col("Footprint", 1.15f, end = true),
    Col("Disk R", 0.85f, end = true),
    Col("Disk W", 0.85f, end = true),
    Col("CPU", 0.65f, end = true),
    Col("Uptime", 0.95f, end = true),
    Col("Flags", 1.0f),
)

private fun compactCols(store: Boolean) = listOf(
    Col("Type", 2.25f),
    Col("Project", 1.3f),
    Col("PID", 0.8f, end = true),
    Col("RSS", 1.0f, end = true),
    Col("Heap", 0.95f, end = true),
    Col(if (store) "YGCT (s)" else "GCT (s)", 0.75f, end = true),
    Col("CPU", 0.65f, end = true),
    Col("Uptime", 0.95f, end = true),
    Col("Flags", 1.15f),
)

private val WIDE_COLS = listOf(
    Col("Type", 2.0f),
    Col("Project", 1.4f),
    Col("PID", 0.85f, end = true),
    Col("RSS", 0.95f, end = true),
    Col("Heap used", 0.95f, end = true),
    Col("YGCT (s)", 0.75f, end = true),
    Col("FGCT (s)", 0.75f, end = true),
    Col("CGCT (s)", 0.75f, end = true),
    Col("GCT (s)", 0.75f, end = true),
    Col("CPU", 0.65f, end = true),
    Col("Uptime", 0.95f, end = true),
    Col("Flags", 1.2f),
)

@Composable
@OptIn(ExperimentalMaterial3Api::class)
fun LiveMonitorScreen(state: LiveUiState, onSelect: (Long) -> Unit) {
    val store = LocalJvmAccess.current != null
    val compact = remember(store) { compactCols(store) }
    var groupedView by remember { mutableStateOf(false) }
    var collapsedSections by remember { mutableStateOf(emptySet<BuildSystem>()) }
    var sortField by remember { mutableStateOf(LiveSortField.RSS) }
    var sortDescending by remember { mutableStateOf(true) }
    val selectedPid = when (val d = state.detail) {
        is DetailState.Selected -> d.process.pid
        is DetailState.Ended -> d.lastKnown.pid
        else -> null
    }

    Column(modifier = Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
        SummaryHeader(
            state,
            groupedView = groupedView,
            onGroupedViewChange = { groupedView = it },
            sortLabel = "${sortField.label} ${if (sortDescending) "desc" else "asc"}",
            onSelectPeakMemoryPid = onSelect,
        )
        if (state.isLoading) {
            EmptyState("Scanning for Gradle and Bazel processes...", modifier = Modifier.weight(1f))
        } else if (state.isEmpty) {
            EmptyState("No Gradle processes are running right now.", modifier = Modifier.weight(1f))
        } else {
            val concurrent = remember(state.processes) { Badges.concurrentSameProjectPids(state.processes) }
            val listFocus = remember { FocusRequester() }
            val listState = rememberLazyListState()
            val coroutineScope = rememberCoroutineScope()
            var currentSelectableItems by remember { mutableStateOf<List<Pair<LiveProcessRow, Int>>>(emptyList()) }
            // Request once when the table appears — not on every poll, which would steal focus.
            LaunchedEffect(Unit) { listFocus.requestFocus() }
            fun moveSelection(delta: Int) {
                val items = currentSelectableItems
                val currentIndex = selectedPid?.let { pid -> items.indexOfFirst { it.first.targetPid == pid } }
                    ?.takeIf { it >= 0 }
                val next = cycleIndex(items.size, currentIndex, delta) ?: return
                val (row, lazyIndex) = items[next]
                onSelect(row.targetPid)
                val visible = listState.layoutInfo.visibleItemsInfo
                if (visible.none { it.index == lazyIndex }) {
                    coroutineScope.launch { listState.scrollToItem(lazyIndex) }
                }
            }
            Row(modifier = Modifier.weight(1f).padding(Space.lg)) {
                Surface(
                    modifier = Modifier.weight(1.6f).fillMaxSize(),
                    shape = RoundedCornerShape(Radius.md),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    BoxWithConstraints(
                        modifier = Modifier
                            .fillMaxSize()
                            .focusRequester(listFocus)
                            .focusable()
                            .testTag("live-process-list")
                            .onPreviewKeyEvent { event ->
                                if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                                when (event.key) {
                                    Key.DirectionDown -> { moveSelection(1); true }
                                    Key.DirectionUp -> { moveSelection(-1); true }
                                    Key.S -> {
                                        if (event.isShiftPressed) {
                                            sortDescending = !sortDescending
                                        } else {
                                            sortField = nextLiveSortField(
                                                sortField,
                                                includeHeap = state.processes.any { it.isJvm },
                                            )
                                        }
                                        true
                                    }
                                    else -> false
                                }
                            },
                    ) {
                        val isWide = maxWidth >= WIDE_TABLE_MIN_WIDTH
                        val sections = remember(state.processes, groupedView, collapsedSections, isWide, sortField, sortDescending) {
                            buildProcessSections(
                                processes = state.processes,
                                groupedView = groupedView,
                                collapsedSections = collapsedSections,
                                sortField = sortField,
                                sortDescending = sortDescending,
                                isWide = isWide,
                            )
                        }
                        val selectableItems = remember(sections) {
                            buildList {
                                var lazyIndex = 0
                                for (section in sections) {
                                    lazyIndex++ // section header
                                    if (!section.collapsed) {
                                        lazyIndex++ // column header
                                        for (row in section.rows) {
                                            add(row to lazyIndex)
                                            lazyIndex++
                                        }
                                    }
                                }
                            }
                        }
                        currentSelectableItems = selectableItems
                        LazyColumn(
                            state = listState,
                            modifier = Modifier.fillMaxSize(),
                        ) {
                            sections.forEach { section ->
                                val cols = colsForPolicy(section.columnPolicy, compact)
                                item(key = "section-${section.buildSystem.name}") {
                                    BuildSystemSectionHeader(
                                        section = section,
                                        onToggle = {
                                            collapsedSections = if (section.buildSystem in collapsedSections) {
                                                collapsedSections - section.buildSystem
                                            } else {
                                                collapsedSections + section.buildSystem
                                            }
                                        },
                                    )
                                }
                                if (!section.collapsed) {
                                    item(key = "header-${section.buildSystem.name}") {
                                        TableHeader(cols)
                                    }
                                    items(
                                        section.rows,
                                        key = { "proc-${section.buildSystem.name}-${it.targetPid}-${it.process.startTimeMs}" },
                                    ) { row ->
                                        ProcessRow(
                                            row,
                                            cols,
                                            section.columnPolicy,
                                            row.targetPid == selectedPid,
                                            row.process.pid in concurrent,
                                            state::isPermissionDegraded,
                                        ) { pid ->
                                            onSelect(pid)
                                            listFocus.requestFocus()
                                        }
                                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                                    }
                                }
                            }
                        }
                        VerticalScrollbar(
                            adapter = rememberScrollbarAdapter(listState),
                            modifier = Modifier.align(Alignment.CenterEnd).fillMaxHeight(),
                            style = horizontalScrollbarStyle(),
                        )
                    }
                }
                Spacer(Modifier.width(Space.lg))
                Column(modifier = Modifier.weight(1f).fillMaxSize()) {
                    DetailCard(state.detail, state.processes, state.host, state.capabilities, state.diagnostics, state.lifecycle, state.recentBuilds, state.daemonLog, modifier = Modifier.weight(2f).fillMaxWidth())
                    when {
                        showsDaemonLogCard(state.detail) -> {
                            Spacer(Modifier.padding(Space.xs))
                            LogCard(state.tailState, state.daemonLog, modifier = Modifier.weight(1f).fillMaxWidth())
                        }
                        showsBazelLogCard(state.detail) -> {
                            Spacer(Modifier.padding(Space.xs))
                            BazelLogCard(state.tailState, state.daemonLog, modifier = Modifier.weight(1f).fillMaxWidth())
                        }
                    }
                }
            }
        }
        PrivacyNotice()
    }
}

@Composable
@OptIn(ExperimentalMaterial3Api::class)
private fun SummaryHeader(
    state: LiveUiState,
    groupedView: Boolean,
    onGroupedViewChange: (Boolean) -> Unit,
    sortLabel: String,
    onSelectPeakMemoryPid: (Long) -> Unit,
) {
    Column {
        ScreenHeader("Process monitor") {
            val degraded = state.pollError != null
            val statusColor = if (degraded) LocalAccentColors.current.warn else LocalAccentColors.current.success
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
                androidx.compose.foundation.layout.Box(
                    modifier = Modifier.size(7.dp).background(statusColor, androidx.compose.foundation.shape.CircleShape),
                )
                Text(
                    if (degraded) "DEGRADED" else "MONITORING",
                    style = MaterialTheme.typography.labelSmall,
                    color = statusColor,
                )
                Text(
                    "Sort $sortLabel",
                    modifier = Modifier.testTag("live-sort-label"),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                SingleChoiceSegmentedButtonRow {
                    VIEW_MODE_OPTIONS.forEachIndexed { index, (label, grouped) ->
                        SegmentedButton(
                            selected = groupedView == grouped,
                            onClick = { onGroupedViewChange(grouped) },
                            shape = SegmentedButtonDefaults.itemShape(index, VIEW_MODE_OPTIONS.size),
                            icon = {},
                            label = { Text(label) },
                        )
                    }
                }
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = Space.lg, end = Space.lg, bottom = Space.md),
            horizontalArrangement = Arrangement.spacedBy(Space.sm),
        ) {
            StatTile("Processes", state.summary.activeProcessCount.toString(), Modifier.weight(1f), icon = Icons.Filled.Memory)
            StatTile("Resident memory", "${state.summary.totalRssMb} MB", Modifier.weight(1f), icon = Icons.Filled.Storage, accent = LocalAccentColors.current.info)
            val peakPid = state.summary.highestMemoryPid
            StatTile(
                label = "Peak memory PID",
                value = peakPid?.toString() ?: "—",
                modifier = Modifier.weight(1f).testTag("peak-memory-pid-tile"),
                icon = Icons.AutoMirrored.Filled.TrendingUp,
                accent = LocalAccentColors.current.warn,
                onClick = peakPid?.let { pid -> { onSelectPeakMemoryPid(pid) } },
            )
            StatTile("Attributed projects", state.summary.activeProjectCount.toString(), Modifier.weight(1f), icon = Icons.Filled.FolderOpen, accent = LocalAccentColors.current.brand)
        }
    }
}

private fun colsForPolicy(policy: SectionColumnPolicy, compact: List<Col>): List<Col> = when (policy) {
    SectionColumnPolicy.JVM_WIDE -> WIDE_COLS
    SectionColumnPolicy.JVM_COMPACT -> compact
    SectionColumnPolicy.NATIVE -> NATIVE_COLS
    SectionColumnPolicy.MIXED -> MIXED_COLS
}

@Composable
private fun BuildSystemSectionHeader(
    section: BuildSystemSection,
    onToggle: () -> Unit,
) {
    val cpuText = section.summary.totalCpuPercent?.let {
        " · ${String.format(Locale.ROOT, "%.0f%%", it)} CPU"
    }.orEmpty()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
            .clickable(onClick = onToggle)
            .testTag("build-system-section-${section.buildSystem.name.lowercase()}")
            .padding(horizontal = Space.md, vertical = Space.xs),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(Space.xs),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                if (section.collapsed) "▶" else "▼",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                "${section.title} (${section.summary.processCount})",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
            )
        }
        val footprintText = section.summary.totalFootprintBytes
            ?.takeIf { section.buildSystem == BuildSystem.XCODE }
            ?.let { " · ${it.metricBytesCompact()} footprint" }
            .orEmpty()
        Text(
            "${section.summary.totalRssMb} MB RSS$cpuText$footprintText",
            style = MaterialTheme.typography.labelMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
}

@Composable
private fun ProcessRow(
    row: LiveProcessRow,
    cols: List<Col>,
    policy: SectionColumnPolicy,
    selected: Boolean,
    concurrent: Boolean,
    isDegraded: (GradleProcess) -> Boolean,
    onSelect: (Long) -> Unit,
) {
    val p = row.process
    val bg = if (selected) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.65f) else MaterialTheme.colorScheme.surface
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .background(bg)
            .clickable { onSelect(p.pid) }
            .padding(horizontal = Space.md, vertical = 7.dp),
        horizontalArrangement = Arrangement.spacedBy(Space.sm),
        verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
    ) {
        var colIndex = 0
        CellSlot(cols[colIndex++]) {
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
                if (row.depth > 0 || row.isGroupRoot) {
                    Text(if (row.isGroupRoot) "▾" else "└", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (row.depth > 0) Spacer(Modifier.width((row.depth * 4).dp))
                ProcessTypeIcon(p.type, size = 16.dp)
                Text(p.displayLabel(), style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (policy == SectionColumnPolicy.MIXED) {
            Cell(p.runtime.displayName(), cols[colIndex++], muted = !p.isJvm)
        }
        val projectLabel = displayProjectLabel(p)
        Cell(projectLabel ?: "—", cols[colIndex++], muted = projectLabel == null)
        Cell(p.pid.toString(), cols[colIndex++])
        Cell("${p.rssMemoryMb} MB", cols[colIndex++])
        when (policy) {
            SectionColumnPolicy.NATIVE -> {
                Cell(p.physicalFootprintBytes.metricBytesCompact(), cols[colIndex++], muted = p.physicalFootprintBytes == null)
                Cell(p.diskReadBytes.metricBytesCompact(), cols[colIndex++], muted = p.diskReadBytes == null)
                Cell(p.diskWriteBytes.metricBytesCompact(), cols[colIndex++], muted = p.diskWriteBytes == null)
                Cell(LiveMetricLabels.cpuCompact(p.cpuPercent), cols[colIndex++], muted = p.cpuPercent == null)
            }
            SectionColumnPolicy.MIXED -> {
                Cell(LiveMetricLabels.cpuCompact(p.cpuPercent), cols[colIndex++], muted = p.cpuPercent == null)
                Cell(p.threadCount?.toString() ?: "—", cols[colIndex++], muted = p.threadCount == null)
            }
            SectionColumnPolicy.JVM_WIDE, SectionColumnPolicy.JVM_COMPACT -> {
                Cell(p.heapSummary(), cols[colIndex++], muted = p.liveHeap?.available != true)
                if (policy == SectionColumnPolicy.JVM_WIDE) {
                    Cell(p.youngGcTimeSeconds.gcTimeCompact(), cols[colIndex++], muted = p.youngGcTimeSeconds == null)
                    Cell(p.fullGcTimeSeconds.gcTimeCompact(), cols[colIndex++], muted = p.fullGcTimeSeconds == null)
                    Cell(p.concurrentGcTimeSeconds.gcTimeCompact(), cols[colIndex++], muted = p.concurrentGcTimeSeconds == null)
                }
                val gcSeconds = if (LocalJvmAccess.current != null && policy == SectionColumnPolicy.JVM_COMPACT) {
                    p.youngGcTimeSeconds
                } else p.totalGcTimeSeconds
                Cell(gcSeconds.gcTimeCompact(), cols[colIndex++], muted = gcSeconds == null)
                Cell(LiveMetricLabels.cpuCompact(p.cpuPercent), cols[colIndex++], muted = p.cpuPercent == null)
            }
        }
        val uptimeCol = cols[colIndex++]
        CellSlot(uptimeCol) {
            UptimeText(
                startTimeMs = p.startTimeMs,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                textAlign = if (uptimeCol.end) TextAlign.End else TextAlign.Start,
                color = MaterialTheme.colorScheme.onSurface,
            )
        }
        Row(modifier = Modifier.weight(cols[colIndex].weight), horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
            Badges.memoryBadge(p.rssMemoryMb)?.let { MemoryBadge(it) }
            if (concurrent) ConcurrentBadge()
            if (p.automated) AutomatedBadge()
            if (isDegraded(p)) Text("🔒", style = MaterialTheme.typography.bodySmall)
        }
    }
}

private fun showsDaemonLogCard(detail: DetailState): Boolean = when (detail) {
    is DetailState.NoSelection -> true
    is DetailState.Selected -> detail.process.type == ProcessType.GRADLE_DAEMON
    is DetailState.Ended -> detail.lastKnown.type == ProcessType.GRADLE_DAEMON
}

private fun showsBazelLogCard(detail: DetailState): Boolean = when (detail) {
    is DetailState.Selected -> detail.process.type == ProcessType.BAZEL_SERVER
    is DetailState.Ended -> detail.lastKnown.type == ProcessType.BAZEL_SERVER
    is DetailState.NoSelection -> false
}

private fun detailCardTitle(detail: DetailState): String = when (detail) {
    is DetailState.Selected -> detail.process.type.detailPanelTitle()
    is DetailState.Ended -> detail.lastKnown.type.detailPanelTitle()
    is DetailState.NoSelection -> "Process detail"
}

@Composable
private fun DetailCard(
    detail: DetailState,
    processes: List<GradleProcess>,
    host: ContextState<HostContext>,
    capabilities: ContextState<List<MetricCapability>>,
    diagnostics: ContextState<List<ProcessDiagnostic>>,
    lifecycle: ContextState<LifecycleSnapshot>,
    recentBuilds: RecentBuildsState,
    daemonLog: DaemonLog?,
    modifier: Modifier = Modifier,
) {
    SectionCard(detailCardTitle(detail), modifier) {
        when (detail) {
            is DetailState.NoSelection ->
                Text("Select a process to see details.", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
            is DetailState.Selected -> {
                val children = remember(processes, detail.process.pid) {
                    processes.filter {
                        it.pid != detail.process.pid &&
                            (it.parentPid == detail.process.pid || it.ownerPid == detail.process.pid)
                    }
                }
                ProcessDetailInspector(
                    detail.process,
                    children = children,
                    ended = false,
                    host = host,
                    capabilities = capabilities,
                    diagnostics = diagnostics,
                    lifecycle = lifecycle,
                    recentBuilds = recentBuilds,
                    daemonLog = daemonLog,
                )
            }
            is DetailState.Ended -> ProcessDetailInspector(
                detail.lastKnown,
                children = emptyList(),
                ended = true,
                host = host,
                capabilities = capabilities,
                diagnostics = diagnostics,
                lifecycle = lifecycle,
                recentBuilds = recentBuilds,
                daemonLog = daemonLog,
            )
        }
    }
}

private enum class InspectorTab(val label: String, val tag: String) {
    OVERVIEW("Overview", "overview"), DIAGNOSTICS("Diagnostics", "diagnostics"), JVM("JVM", "jvm"), OS_IO("OS / I/O", "os-io"),
    PROCESS("Process", "process"), GRADLE("Gradle", "gradle"), BAZEL("Bazel", "bazel"),
}

@Composable
private fun IncarnationLanePane(lifecycle: ContextState<LifecycleSnapshot>) {
    DetailSection("Incarnation lane")
    when (lifecycle) {
        ContextState.Unavailable -> Text("Lifecycle unavailable on this collector.")
        ContextState.Loading -> Text("Loading incarnation lane…")
        ContextState.Error -> Text("Lifecycle request failed.")
        is ContextState.Loaded -> {
            val snapshot = lifecycle.value
            if (snapshot.limitations.isNotEmpty()) {
                DetailRow("Limitations", snapshot.limitations.joinToString(", "))
            }
            if (snapshot.lanes.isEmpty()) {
                Text("No observed incarnation in this window. Unobserved processes are omitted.")
            }
            snapshot.lanes.forEach { lane ->
                DetailRow("Exit time", "unknown")
                lane.disappearanceDetectedAtMs?.let { detected ->
                    DetailRow("Disappearance detected", "$detected (missed poll, not an exit)")
                }
                DetailRow("Association", lane.association.ifBlank { "none" })
                if (lane.gaps.isEmpty()) {
                    DetailRow("Gaps", "none")
                } else {
                    DetailRow("Gaps", "${lane.gaps.size} unknown")
                    lane.gaps.forEach { gap ->
                        DetailRow("Unknown interval", "${gap.fromMs}..${gap.untilMs}")
                    }
                }
                if (lane.limitations.isNotEmpty()) {
                    DetailRow("Lane limitations", lane.limitations.joinToString(", "))
                }
                Column(Modifier.fillMaxWidth().testTag("incarnation-lane-${lane.processInstanceId}")) {
                    val segments = lifecycleLaneSegments(
                        snapshot.sinceMs,
                        snapshot.untilMs,
                        lane.firstObservedMs,
                        lane.lastObservedMs,
                        lane.gaps,
                    )
                    val weights = lifecycleLaneWeights(segments)
                    if (weights.isNotEmpty()) {
                        Row(Modifier.fillMaxWidth().height(14.dp)) {
                            segments.zip(weights).forEach { (segment, weight) ->
                                if (weight > 0f) {
                                    val color = when (segment.kind) {
                                        LifecycleSegmentKind.OBSERVED -> MaterialTheme.colorScheme.primary
                                        LifecycleSegmentKind.UNKNOWN -> MaterialTheme.colorScheme.tertiary
                                        LifecycleSegmentKind.UNOBSERVED -> MaterialTheme.colorScheme.outlineVariant
                                    }
                                    Box(Modifier.weight(weight).fillMaxHeight().background(color))
                                }
                            }
                        }
                        Text(
                            "Bar: not observed, observed, unknown gap. Exit time is not on the bar.",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                DetailRow("PID", lane.pid.toString())
                DetailRow("Host", lane.hostId.ifBlank { "n/a" })
                DetailRow("OS create", lane.createTimeMs.toString())
                DetailRow("First observed", lane.firstObservedMs.toString())
                DetailRow("Last observed", lane.lastObservedMs.toString())
                DetailRow("State", lane.state.ifBlank { "n/a" })
                DetailRow("Sessions", if (lane.sessions.isEmpty()) "none" else lane.sessions.joinToString(", "))
            }
        }
    }
}

@Composable
private fun DiagnosticsPane(diagnostics: ContextState<List<ProcessDiagnostic>>) {
    DetailSection("Diagnostics")
    when (diagnostics) {
        ContextState.Unavailable -> Text("Diagnostics unavailable on this collector.")
        ContextState.Loading -> Text("Loading diagnostics…")
        ContextState.Error -> Text("Diagnostics request failed.")
        is ContextState.Loaded -> {
            if (diagnostics.value.isEmpty()) {
                Text("No rules ran. This is not a healthy verdict.")
            } else {
                diagnostics.value.forEach { rule ->
                    DetailSection(rule.ruleId.ifBlank { "rule" })
                    DetailRow("Assessment", rule.assessment.ifBlank { "n/a" })
                    DetailRow("Severity", rule.severity.ifBlank { "n/a" })
                    if (rule.explanation.isNotBlank()) DetailRow("Explanation", rule.explanation)
                    if (rule.limitations.isNotEmpty()) DetailRow("Limitations", rule.limitations.joinToString(", "))
                }
            }
        }
    }
}

@Composable
private fun DetailRow(label: String, value: String) {
    if (LocalJvmAccess.current != null && (value.isBlank() || value == "unavailable" || value == "—" || value == "n/a")) return
    SharedDetailRow(label, value)
}

@Composable
private fun GradleProcess.heapSummary(): String {
    if (LocalJvmAccess.current == null) return LiveMetricLabels.liveHeapUsedCompact(liveHeap)
    return liveHeap?.takeIf { it.available }?.usedMb?.let { "~$it MB" } ?: "—"
}

@Composable
private fun StoreHeapField(p: GradleProcess, access: GradleAccess, ended: Boolean) {
    val heap = p.liveHeap
    val estimate = heap?.takeIf { it.available }?.usedMb
    if (estimate != null) {
        DetailRow("Heap estimate", "$estimate MB")
        return
    }
    val reason = when {
        ended -> "No heap estimate was available at the last sample."
        !access.ready -> access.status
        !access.connected -> "Enable JVM monitoring in Settings → Data Sources to see G1 heap estimates."
        heap?.unavailableReason == PARALLEL_HEAP_REASON ->
            "Parallel GC can report stale heap values. Heap estimates require G1."
        else -> "No readable G1 counters for this process. Its counter file may be missing or the JVM may use another collector."
    }
    DetailRow("Heap", reason)
}

@Composable
private fun ProcessDetailInspector(
    p: GradleProcess,
    children: List<GradleProcess>,
    ended: Boolean,
    host: ContextState<HostContext>,
    capabilities: ContextState<List<MetricCapability>>,
    diagnostics: ContextState<List<ProcessDiagnostic>>,
    lifecycle: ContextState<LifecycleSnapshot>,
    recentBuilds: RecentBuildsState,
    daemonLog: DaemonLog?,
) {
    var selectedTab by remember(p.pid) { mutableStateOf(InspectorTab.OVERVIEW) }
    val isJvm = p.isJvm
    val access = LocalJvmAccess.current
    val store = access != null
    val hasDiagnostics = diagnostics is ContextState.Loaded && diagnostics.value.isNotEmpty()
    val hasCommand = p.commandLine.isNotBlank()
    val tabs = remember(p.type, p.runtime, store, hasDiagnostics, hasCommand, p.workingDirectory) {
        InspectorTab.entries.filter {
            (it != InspectorTab.JVM || isJvm) &&
                (it != InspectorTab.DIAGNOSTICS || !store || hasDiagnostics) &&
                (it != InspectorTab.PROCESS || !store || hasCommand || !p.workingDirectory.isNullOrBlank()) &&
                (it != InspectorTab.GRADLE || p.type == ProcessType.GRADLE_DAEMON) &&
                (it != InspectorTab.BAZEL || p.type == ProcessType.BAZEL_SERVER)
        }
    }
    val activeTab = selectedTab.takeIf { it in tabs } ?: InspectorTab.OVERVIEW
    LaunchedEffect(activeTab) { selectedTab = activeTab }
    Column(Modifier.fillMaxSize().testTag("process-detail-inspector")) {
        Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
            ProcessTypeIcon(p.type, size = 18.dp)
            val titlePrefix = "PID ${p.pid} · ${p.displayLabel()} · "
            if (ended) {
                Text("$titlePrefix—", fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodySmall)
                Text("● Process ended", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.labelSmall)
            } else {
                UptimeText(
                    startTimeMs = p.startTimeMs,
                    prefix = titlePrefix,
                    fontWeight = FontWeight.SemiBold,
                    style = MaterialTheme.typography.bodySmall,
                )
            }
        }
        val vitals = if (isJvm) {
            "RSS ${p.rssMemoryMb} MB · CPU ${LiveMetricLabels.cpuCompact(p.cpuPercent)} · Heap ${p.heapSummary()}"
        } else {
            "RSS ${p.rssMemoryMb} MB · Footprint ${p.physicalFootprintBytes.metricBytesCompact()} · CPU ${LiveMetricLabels.cpuCompact(p.cpuPercent)}"
        }
        Text(vitals, style = MaterialTheme.typography.bodySmall, modifier = Modifier.testTag("process-detail-vitals"))
        if (children.isNotEmpty()) {
            Column(Modifier.heightIn(max = 80.dp).verticalScroll(rememberScrollState()).testTag("child-processes")) {
                children.forEach { child -> ChildProcessRow(child) }
            }
        }
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .selectableGroup()
                .padding(top = Space.xs),
            horizontalArrangement = Arrangement.spacedBy(Space.xs),
        ) {
            tabs.forEach { tab ->
                val isSelected = activeTab == tab
                Column(
                    modifier = Modifier
                        .selectable(
                            selected = isSelected,
                            role = Role.Tab,
                            onClick = { selectedTab = tab },
                        )
                        .testTag("process-detail-tab-${tab.tag}")
                        .padding(horizontal = Space.sm, vertical = Space.xs),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        tab.label,
                        maxLines = 1,
                        softWrap = false,
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                        color = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(4.dp))
                    Box(
                        modifier = Modifier
                            .height(2.dp)
                            .width(if (isSelected) 28.dp else 0.dp)
                            .background(MaterialTheme.colorScheme.primary),
                    )
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).testTag("process-detail-scroll")) {
            when (activeTab) {
                InspectorTab.DIAGNOSTICS -> DiagnosticsPane(diagnostics)
                InspectorTab.OVERVIEW -> {
                    if (!store || lifecycle is ContextState.Loaded) IncarnationLanePane(lifecycle)
                    DetailSection("Classification")
                    DetailRow("Build system", p.buildSystem.displayName())
                    DetailRow("Runtime", p.runtime.displayName())
                    if (p.toolchain != Toolchain.UNKNOWN) {
                        DetailRow("Toolchain", p.toolchain.displayName())
                    }
                    DetailRow("Process type", p.type.name)
                    DetailSection("Memory")
                    DetailRow("RSS", "${p.rssMemoryMb} MB")
                    DetailRow("Virtual memory", p.virtualMemoryMb.metric("MB"))
                    DetailRow("Proportional (PSS)", p.proportionalBytes.metricBytes())
                    DetailRow("Private committed", p.privateCommittedBytes.metricBytes())
                    DetailRow("Physical footprint", p.physicalFootprintBytes.metricBytes())
                    DetailRow("Peak resident", p.peakResidentBytes.metricBytes())
                    DetailRow("Swap", p.swapMemoryMb.metric("MB"))
                    if (isJvm) {
                        if (access == null) DetailRow("Heap used", LiveMetricLabels.liveHeapUsedDetail(p))
                        else StoreHeapField(p, access, ended)
                        DetailRow(
                            "Heap committed",
                            p.liveHeap?.takeIf { it.available }?.committedMb?.let { "$it MB" } ?: LiveMetricLabels.HEAP_UNAVAILABLE_DETAIL,
                        )
                        DetailRow("Heap limit (-Xmx)", p.maxHeapMb?.let { "$it MB" } ?: LiveMetricLabels.HEAP_UNAVAILABLE_DETAIL)
                        DetailRow(
                            "Heap max (runtime)",
                            p.liveHeap?.takeIf { it.available }?.maxMb?.let { "$it MB" } ?: LiveMetricLabels.HEAP_UNAVAILABLE_DETAIL,
                        )
                    }
                    DetailSection("CPU")
                    DetailRow("CPU", LiveMetricLabels.cpuDetail(p.cpuPercent))
                    DetailRow("CPU user time", p.cpuUserSecondsTotal.activityMetric("s"))
                    DetailRow("CPU system time", p.cpuSystemSecondsTotal.activityMetric("s"))
                    DetailRow("CPU total time", p.cpuTotalSecondsTotal.activityMetric("s"))
                    DetailRow("Cores used", p.cpuCoresUsed.activityMetric())
                    DetailRow("Logical processors", p.logicalProcessorCount.metric())
                    DetailRow("Resource scope", p.resourceScope ?: "unavailable")
                    DetailRow("Active processors", p.activeProcessorCount.metric())

                }
                InspectorTab.JVM -> {
                    DetailSection("JVM")
                    if (access != null) StoreHeapField(p, access, ended)
                    DetailRow("Java", listOfNotNull(p.javaVersion, p.javaVendor).joinToString(" · ").ifBlank { "unavailable" })
                    DetailRow("Java runtime", p.javaRuntimeVersion ?: "unavailable")
                    DetailRow("Java VM", p.javaVmName ?: "unavailable")
                    DetailRow("Java VM version", p.javaVmVersion ?: "unavailable")
                    DetailRow("OS", p.osName ?: "unavailable")
                    DetailRow("OS arch", p.osArch ?: "unavailable")
                    DetailRow("GC", p.gc ?: "unavailable")
                    DetailRow("Metaspace used", p.metaspaceUsedMb.metric("MB"))
                    DetailRow("Metaspace committed", p.metaspaceCommittedMb.metric("MB"))

                    val pools = remember(p.memoryPools) {
                        p.memoryPools.filter { it.used != null || it.committed != null || it.max != null }
                    }
                    val codeCache = remember(p.codeCache) {
                        p.codeCache.filter { it.used != null || it.committed != null || it.max != null }
                    }
                    val jit = p.jit
                    val jitParts = listOfNotNull(
                        jit?.compiledCount?.let { "$it compiled" },
                        jit?.failedCount?.let { "$it failed" },
                        jit?.invalidCount?.let { "$it invalid" },
                        jit?.compilationTimeSeconds?.let { "${it.gcTimeDetail()} compilation time" },
                    )
                    if (pools.isNotEmpty() || codeCache.isNotEmpty() || jitParts.isNotEmpty()) {
                        DetailSection("JVM pools and compilation")
                        pools.forEach { DetailRow(it.name.ifBlank { "Other pool" }, poolDetail(it)) }
                        codeCache.forEach { DetailRow("Code cache · ${it.name.ifBlank { "unnamed" }}", poolDetail(it)) }
                        if (jitParts.isNotEmpty()) DetailRow("JIT", jitParts.joinToString(", "))
                    }

                    if (!store || p.youngGcCount != null || p.oldGcCount != null || p.youngGcTimeSeconds != null) {
                        DetailSection("GC")
                    }
                    DetailRow("Young GC", p.youngGcCount.metric("collections"))
                    DetailRow("Young GC time", p.youngGcTimeMs.metric("ms"))
                    DetailRow("YGCT", p.youngGcTimeSeconds.gcTimeDetail())
                    DetailRow("FGCT", p.fullGcTimeSeconds.gcTimeDetail())
                    DetailRow("CGCT", p.concurrentGcTimeSeconds.gcTimeDetail())
                    DetailRow("GCT", p.totalGcTimeSeconds.gcTimeDetail())
                    DetailRow("Old GC", p.oldGcCount.metric("collections"))
                    DetailRow("Old GC time", p.oldGcTimeMs.metric("ms"))

                }
                InspectorTab.OS_IO -> {
                    if (!store || listOf(p.diskReadBytes, p.diskWriteBytes, p.readBytes, p.writeBytes,
                            p.readOperations, p.writeOperations, p.minorPageFaults, p.majorPageFaults).any { it != null }) {
                        DetailSection("I/O")
                    }
                    DetailRow("Disk read", p.diskReadBytes.metricBytes())
                    DetailRow("Disk write", p.diskWriteBytes.metricBytes())
                    DetailRow("Read", p.readBytes.metricBytes())
                    DetailRow("Write", p.writeBytes.metricBytes())
                    DetailRow("Read operations", p.readOperations.metric())
                    DetailRow("Write operations", p.writeOperations.metric())
                    DetailRow("Minor page faults", p.minorPageFaults.metric())
                    DetailRow("Major page faults", p.majorPageFaults.metric())

                    if (!store || p.threadCount != null || p.openFileDescriptors != null ||
                        p.voluntaryContextSwitches != null || p.involuntaryContextSwitches != null) {
                        DetailSection("Process")
                    }
                    DetailRow("Threads", p.threadCount.metric())
                    DetailRow("Open file descriptors", p.openFileDescriptors.metric())
                    DetailRow("Context switches", listOfNotNull(
                        p.voluntaryContextSwitches?.let { "voluntary $it" },
                        p.involuntaryContextSwitches?.let { "involuntary $it" },
                    ).ifEmpty { listOf("unavailable") }.joinToString(", "))
                    ResourceConstraintFields(p.resourceConstraints)
                    if (!store || host != ContextState.Unavailable) DetailSection("Host context")
                    when (host) {
                        ContextState.Unavailable -> if (!store) Text("Unavailable for this collector")
                        ContextState.Loading -> Text("Loading host context…")
                        ContextState.Error -> Text("Could not load host context")
                        is ContextState.Loaded -> {
                            HostContextFields(host.value)
                        }
                    }
                    if (store && capabilities == ContextState.Unavailable) return@Column
                    var expanded by remember(p.pid, p.startTimeMs) { mutableStateOf(false) }
                    Text(if (expanded) "▾ Collection capabilities" else "▸ Collection capabilities", modifier = Modifier.clickable { expanded = !expanded }, fontWeight = FontWeight.SemiBold)
                    when (capabilities) {
                        ContextState.Unavailable -> if (!store) Text("Unavailable for this collector")
                        ContextState.Loading -> Text("Loading capabilities…")
                        ContextState.Error -> Text("Could not load capabilities")
                        is ContextState.Loaded -> {
                            if (capabilities.value.isEmpty()) Text("No capabilities reported")
                            val groupedCapabilities = remember(capabilities.value) {
                                capabilities.value.groupBy { it.name.split('.').take(2).joinToString(".") }
                            }
                            groupedCapabilities.forEach { (family, metrics) ->
                                val available = metrics.count { it.availability == "available" }
                                DetailRow(family, "$available / ${metrics.size} available")
                                if (expanded) metrics.forEach { DetailRow(it.name, it.availability) }
                            }
                        }
                    }
                }
                InspectorTab.PROCESS -> {
                    DetailRow("Working dir", p.workingDirectory ?: "unavailable")
                    if (store && !hasCommand) return@Column
                    Spacer(Modifier.padding(Space.xs))
                    Text("Command line", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(p.commandLine, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
                }
                InspectorTab.GRADLE -> {
                    DetailRow("Log path", daemonLog?.path?.toString()?.takeIf { it.isNotBlank() } ?: "unavailable")
                    Text("Tail available in the Gradle daemon log card", style = MaterialTheme.typography.bodySmall)
                    DetailSection("Recent builds")
                    when (recentBuilds) {
                        RecentBuildsState.Loading -> Text("Loading recent builds…")
                        RecentBuildsState.Unavailable -> Text("Recent builds unavailable.")
                        is RecentBuildsState.Loaded -> if (recentBuilds.builds.isEmpty()) {
                            Text("No recent builds for this daemon.")
                        } else {
                            recentBuilds.builds.forEach { build ->
                                val started = RECENT_BUILD_TIME_FMT.format(Instant.ofEpochMilli(build.startTimeMs))
                                val duration = build.durationSeconds?.let { String.format(Locale.ROOT, "%.1f s", it) } ?: "—"
                                DetailRow(build.finalStatus.name.replace('_', ' '), "${build.projectPath ?: build.workingDirectory ?: "Unknown project"} · $duration · $started · ${build.inferredSource}${build.agent?.let { " / $it" } ?: ""}")
                            }
                        }
                    }
                }
                InspectorTab.BAZEL -> {
                    val bazelVersion = (recentBuilds as? RecentBuildsState.Loaded)?.builds
                        ?.firstNotNullOfOrNull { it.bazelDetails?.bazelVersion ?: it.bazelProfile?.bazelVersion }
                    DetailSection("Bazel server")
                    DetailRow("Bazel version", bazelVersion ?: "unavailable")
                    DetailRow("Workspace", p.projectPath ?: "unavailable")
                    DetailRow("Output base", p.bazelOutputBase ?: "unavailable")
                    DetailRow("Install base", p.bazelInstallBase ?: "unavailable")
                    DetailRow("Active workers", p.activeWorkerCount.metric())
                    DetailRow("Sandboxed actions", p.activeSandboxedActionCount.metric())
                    DetailRow("Subtree RSS", p.subtreeRssMemoryMb.metric("MB"))
                    DetailRow("Subtree CPU", LiveMetricLabels.cpuDetail(p.subtreeCpuPercent))
                    DetailRow("Log source", daemonLog?.source?.takeIf { it.isNotBlank() } ?: "unavailable")
                    DetailRow("Log path", daemonLog?.path?.toString()?.takeIf { it.isNotBlank() } ?: "unavailable")
                    DetailSection("Recent builds")
                    when (recentBuilds) {
                        RecentBuildsState.Loading -> Text("Loading recent builds…")
                        RecentBuildsState.Unavailable -> Text("Recent builds unavailable.")
                        is RecentBuildsState.Loaded -> if (recentBuilds.builds.isEmpty()) {
                            Text("No Bazel builds captured yet (neither command.profile.gz nor BEP in reach).")
                        } else {
                            recentBuilds.builds.forEach { build ->
                                val started = RECENT_BUILD_TIME_FMT.format(Instant.ofEpochMilli(build.startTimeMs))
                                val duration = build.durationSeconds?.let { String.format(Locale.ROOT, "%.1f s", it) } ?: "—"
                                val peak = build.peakMemoryMb?.let { " · peak $it MB" } ?: ""
                                DetailRow(
                                    build.finalStatus.name.replace('_', ' '),
                                    "${build.projectPath ?: build.workingDirectory ?: "Unknown workspace"} · $duration$peak · $started · ${build.inferredSource}${build.agent?.let { " / $it" } ?: ""}",
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ChildProcessRow(child: GradleProcess) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 3.dp),
    ) {
        Text(
            "${child.type.displayLabel()} · PID ${child.pid}",
            style = MaterialTheme.typography.bodySmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
        )
        Text(
            "RSS ${child.rssMemoryMb} MB · CPU ${LiveMetricLabels.cpuCompact(child.cpuPercent)} · ${child.status.ifBlank { "—" }}",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
        )
        Text(
            "${if (child.projectPath != null) "Project" else "Work dir"} ${child.projectPath ?: child.workingDirectory ?: "—"}",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
        )
        if (child.isJvm) {
            Text(
                "Heap ${child.heapSummary()} · GC ${child.gc ?: "—"}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
        } else {
            Text(
                "Footprint ${child.physicalFootprintBytes.metricBytesCompact()} · Disk R ${child.diskReadBytes.metricBytesCompact()} / W ${child.diskWriteBytes.metricBytesCompact()}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
        }
    }
}

private fun Long?.metric(unit: String = ""): String = this?.let { if (unit.isBlank()) it.toString() else "$it $unit" } ?: "unavailable"

private fun Double?.activityMetric(unit: String = ""): String =
    this?.let { String.format(Locale.ROOT, "%.3f%s", it, if (unit.isBlank()) "" else " $unit") } ?: "unavailable"

private fun Double?.gcTimeDetail(): String = this?.let { String.format(Locale.ROOT, "%.3f s", it) } ?: "—"

private fun poolDetail(pool: JvmMemoryPool): String {
    fun value(raw: JvmRawValue?): String = raw?.let {
        "${it.value} ${it.unit}".trimEnd()
    } ?: "unavailable"
    return "used ${value(pool.used)} · committed ${value(pool.committed)} · max ${value(pool.max)}" +
        (pool.peak?.let { " · peak ${value(it)}" } ?: "")
}

private fun Double?.gcTimeCompact(): String = this?.let { String.format(Locale.ROOT, "%.3f", it) } ?: "—"

private fun Long?.metricBytes(): String = this?.let(::formatBytes) ?: "unavailable"

private fun Long?.metricBytesCompact(): String = this?.let {
    when {
        it >= 1024L * 1024L * 1024L -> String.format(Locale.ROOT, "%.1f GB", it / (1024.0 * 1024.0 * 1024.0))
        it >= 1024L * 1024L -> "${it / (1024L * 1024L)} MB"
        it >= 1024L -> "${it / 1024L} KB"
        else -> "$it B"
    }
} ?: "n/a"

@Composable
private fun LogCard(tailState: LogTailState, daemonLog: DaemonLog?, modifier: Modifier = Modifier) {
    SectionCard("Gradle daemon log", modifier.testTag("gradle-log-card")) {
        Column(modifier = Modifier.fillMaxSize()) {
            DetailRow("Gradle version", daemonLog?.gradleVersion?.takeIf { it.isNotBlank() } ?: "Unavailable")
            DetailRow("Log path", daemonLog?.path?.toString()?.takeIf { it.isNotBlank() } ?: "Unavailable")
            when (tailState) {
                LogTailState.NoSelection -> Text(
                    "Select a Gradle daemon to see its daemon log. History builds also come from these logs.",
                    modifier = Modifier.padding(top = Space.sm),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                LogTailState.Loading -> Text(
                    "Loading Gradle daemon log…",
                    modifier = Modifier.padding(top = Space.sm),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                LogTailState.NoLog -> Text(
                    "No Gradle daemon log was found for this process.",
                    modifier = Modifier.padding(top = Space.sm),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                is LogTailState.Error -> Text(
                    "Gradle daemon log unavailable (${tailState.errorType}).",
                    modifier = Modifier.padding(top = Space.sm),
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalAccentColors.current.warn,
                )
                is LogTailState.Available -> LogView(tailState.lines, modifier = Modifier.weight(1f).fillMaxWidth(), autoScroll = true)
            }
        }
    }
}

@Composable
private fun BazelLogCard(tailState: LogTailState, daemonLog: DaemonLog?, modifier: Modifier = Modifier) {
    SectionCard("Bazel log", modifier.testTag("bazel-log-card")) {
        Column(modifier = Modifier.fillMaxSize()) {
            DetailRow("Log source", daemonLog?.source?.takeIf { it.isNotBlank() } ?: "Unavailable")
            DetailRow("Log path", daemonLog?.path?.toString()?.takeIf { it.isNotBlank() } ?: "Unavailable")
            when (tailState) {
                LogTailState.Loading -> Text(
                    "Loading Bazel log…",
                    modifier = Modifier.padding(Space.md),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                is LogTailState.Error -> Text(
                    "Bazel log unavailable (${tailState.errorType}).",
                    modifier = Modifier.padding(Space.md),
                    color = LocalAccentColors.current.warn,
                )
                is LogTailState.Available -> LogView(tailState.lines, modifier = Modifier.weight(1f).fillMaxWidth(), autoScroll = true)
                LogTailState.NoLog, LogTailState.NoSelection -> Text(
                    "No Bazel log available yet (command.log / server/jvm.out). Completed builds appear under History → Bazel when command.profile.gz or BEP is in reach (Daemonitor never enables BEP).",
                    modifier = Modifier.padding(Space.md),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    style = MaterialTheme.typography.bodySmall,
                )
            }
        }
    }
}
/**
 * Leaf composable that owns its own 1-second wall-clock tick so uptime advances smoothly between
 * polls without triggering recomposition of the surrounding table or detail inspector.
 */
@Composable
private fun UptimeText(
    startTimeMs: Long,
    modifier: Modifier = Modifier,
    prefix: String = "",
    style: TextStyle = MaterialTheme.typography.bodySmall,
    fontWeight: FontWeight? = null,
    color: Color = Color.Unspecified,
    textAlign: TextAlign? = null,
    maxLines: Int = Int.MAX_VALUE,
    overflow: TextOverflow = TextOverflow.Clip,
) {
    var nowMs by remember { mutableStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1_000)
            nowMs = System.currentTimeMillis()
        }
    }
    Text(
        text = if (prefix.isEmpty()) formatUptime(startTimeMs, nowMs) else "$prefix${formatUptime(startTimeMs, nowMs)}",
        modifier = modifier,
        style = style,
        fontWeight = fontWeight,
        color = color,
        textAlign = textAlign,
        maxLines = maxLines,
        overflow = overflow,
    )
}
