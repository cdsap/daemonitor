package io.github.cdsap.daemonitor.ui.common

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Dns
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.Memory
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Speed
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.cdsap.daemonitor.BuildInfo
import io.github.cdsap.daemonitor.ui.settings.McpUiState

private val RailWidth = 232.dp

/** Top-level navigation: a left rail. SSH management is the Connections destination. */
@Composable
fun AppScaffold(
    liveContent: @Composable () -> Unit,
    visualContent: @Composable () -> Unit = {},
    historyContent: @Composable () -> Unit,
    connectionsContent: (@Composable () -> Unit)? = null,
    settingsContent: @Composable () -> Unit,
    settingsNotificationCount: Int = 0,
    mcpState: McpUiState? = McpUiState.Stopped,
    buildInfo: BuildInfo = BuildInfo.current,
) {
    var selectedTab by remember { mutableStateOf(0) }
    Row(modifier = Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
        NavigationRail(
            selectedTab = selectedTab,
            showConnections = connectionsContent != null,
            onSelectTab = { selectedTab = it },
            settingsNotificationCount = settingsNotificationCount,
        )
        Box(
            modifier = Modifier
                .width(1.dp)
                .fillMaxHeight()
                .background(MaterialTheme.colorScheme.outlineVariant),
        )
        Column(modifier = Modifier.weight(1f).fillMaxHeight()) {
            AppHeader(buildInfo = buildInfo, mcpState = mcpState)
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Column(modifier = Modifier.weight(1f)) {
                when (selectedTab) {
                    0 -> liveContent()
                    1 -> visualContent()
                    2 -> historyContent()
                    CONNECTIONS_TAB -> connectionsContent?.invoke()
                    else -> settingsContent()
                }
            }
        }
    }
}

@Composable
private fun NavigationRail(
    selectedTab: Int,
    showConnections: Boolean,
    onSelectTab: (Int) -> Unit,
    settingsNotificationCount: Int,
) {
    Column(
        modifier = Modifier
            .width(RailWidth)
            .fillMaxHeight()
            .background(MaterialTheme.colorScheme.surface)
            .verticalScroll(rememberScrollState())
            .padding(horizontal = Space.sm, vertical = Space.lg)
            .testTag("nav-rail"),
        verticalArrangement = Arrangement.spacedBy(Space.xs),
    ) {
        NAV_ITEMS.forEachIndexed { index, item ->
            if (index == CONNECTIONS_TAB && !showConnections) return@forEachIndexed
            val selected = selectedTab == index
            val label = item.label(settingsNotificationCount)
            val container = if (selected) MaterialTheme.colorScheme.primaryContainer else Color.Transparent
            val content = if (selected) {
                MaterialTheme.colorScheme.onPrimaryContainer
            } else {
                MaterialTheme.colorScheme.onSurface
            }
            val iconTint = if (selected) content else MaterialTheme.colorScheme.onSurfaceVariant
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(Radius.lg))
                    .background(container)
                    .clickable { onSelectTab(index) }
                    .semantics { this.selected = selected }
                    .padding(horizontal = Space.md, vertical = Space.sm)
                    .testTag("nav-${item.label.lowercase()}"),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(Space.sm),
            ) {
                Icon(item.icon, contentDescription = null, modifier = Modifier.size(18.dp), tint = iconTint)
                Text(label, style = MaterialTheme.typography.titleMedium, color = content)
            }
        }
    }
}

/** Brand, MCP status, and version. Destinations live in the left rail. */
@Composable
private fun AppHeader(
    buildInfo: BuildInfo,
    mcpState: McpUiState?,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(56.dp)
            .background(MaterialTheme.colorScheme.surface)
            .padding(horizontal = Space.lg),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Space.sm),
    ) {
        Image(
            painter = classpathBitmapPainter("icon/daemonitor.png"),
            contentDescription = "Daemonitor logo",
            modifier = Modifier.size(28.dp),
        )
        Text(
            "Daemonitor",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Spacer(modifier = Modifier.weight(1f))
        if (mcpState != null) McpStatusIcon(mcpState)
        Text(
            "v${buildInfo.version} · ${buildInfo.commit}",
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun McpStatusIcon(mcpState: McpUiState) {
    val accents = LocalAccentColors.current
    val (contentDescription, tint, background) = when (mcpState) {
        McpUiState.Stopped -> Triple("MCP stopped", accents.neutral, accents.neutralBg)
        McpUiState.Starting -> Triple("MCP starting", accents.warn, accents.warnBg)
        is McpUiState.Running -> Triple("MCP running", accents.success, accents.successBg)
        is McpUiState.Failed -> Triple("MCP failed", accents.danger, accents.dangerBg)
    }
    Box(
        modifier = Modifier
            .size(32.dp)
            .background(background, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            Icons.Filled.Hub,
            contentDescription = contentDescription,
            tint = tint,
            modifier = Modifier.size(18.dp),
        )
    }
}

private data class NavItem(val label: String, val icon: ImageVector) {
    fun label(settingsNotificationCount: Int): String =
        if (label == "Settings" && settingsNotificationCount > 0) {
            "$label ($settingsNotificationCount)"
        } else {
            label
        }
}

private const val CONNECTIONS_TAB = 3

private val NAV_ITEMS = listOf(
    NavItem("Live", Icons.Filled.Speed),
    NavItem("Visual", Icons.Filled.Memory),
    NavItem("History", Icons.Filled.History),
    NavItem("Connections", Icons.Filled.Dns),
    NavItem("Settings", Icons.Filled.Settings),
)
