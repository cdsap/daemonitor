package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import io.github.cdsap.daemonitor.remote.HostPhase
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.HostUiState
import io.github.cdsap.daemonitor.ui.common.LocalAccentColors
import io.github.cdsap.daemonitor.ui.common.Radius
import io.github.cdsap.daemonitor.ui.common.ScreenHeader
import io.github.cdsap.daemonitor.ui.common.Space

/** Where SSH aliases are managed. The Live screen selects among the ones saved here. */
@Composable
fun ConnectionsScreen(
    state: HostUiState,
    onSelect: (HostTarget) -> Unit,
    onAddAlias: (String) -> Unit,
    onRemoveAlias: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    var draft by rememberSaveable { mutableStateOf("") }
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .background(MaterialTheme.colorScheme.background)
            .testTag("connections-screen"),
    ) {
        ScreenHeader("Connections")
        Text(
            "The connection marked Current is the one Live reads. Switch it here or from the selector on Live.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = Space.lg),
        )
        Spacer(Modifier.height(Space.md))
        Surface(
            modifier = Modifier.fillMaxWidth().padding(horizontal = Space.lg),
            shape = RoundedCornerShape(Radius.md),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        ) {
            Column {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(38.dp)
                        .background(MaterialTheme.colorScheme.surfaceVariant)
                        .padding(horizontal = Space.md),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("Saved", style = MaterialTheme.typography.labelMedium)
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                ConnectionRow("This machine", state.target == HostTarget.ThisMachine, "connection-local") {
                    onSelect(HostTarget.ThisMachine)
                }
                state.aliases.forEach { alias ->
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    ConnectionRow(
                        alias,
                        state.target == HostTarget.Remote(alias),
                        "connection-$alias",
                        onRemove = { onRemoveAlias(alias) },
                    ) {
                        onSelect(HostTarget.Remote(alias))
                    }
                }
                val failure = state.message?.takeIf { state.phase == HostPhase.Failed || state.phase == HostPhase.Stale }
                if (failure != null) {
                    Text(
                        failure,
                        style = MaterialTheme.typography.bodySmall,
                        color = LocalAccentColors.current.danger,
                        modifier = Modifier.padding(horizontal = Space.md, vertical = Space.sm),
                    )
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Row(
                    modifier = Modifier.fillMaxWidth().padding(Space.md),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(Space.sm),
                ) {
                    OutlinedTextField(
                        value = draft,
                        onValueChange = { draft = it },
                        singleLine = true,
                        label = { Text("SSH alias") },
                        modifier = Modifier.weight(1f, fill = false).widthIn(max = 360.dp).testTag("host-alias-field"),
                    )
                    Button(
                        onClick = {
                            onAddAlias(draft)
                            draft = ""
                        },
                        modifier = Modifier.testTag("host-alias-add"),
                    ) { Text("Add") }
                }
            }
        }
        Spacer(Modifier.height(Space.lg))
    }
}

@Composable
private fun ConnectionRow(
    label: String,
    selected: Boolean,
    tag: String,
    onRemove: (() -> Unit)? = null,
    onClick: () -> Unit,
) {
    val background = if (selected) MaterialTheme.colorScheme.primaryContainer else Color.Transparent
    val color = if (selected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurface
    Row(
        modifier = Modifier
            .padding(horizontal = Space.sm, vertical = Space.xs)
            .fillMaxWidth()
            .clip(RoundedCornerShape(Radius.lg))
            .background(background)
            .clickable(onClick = onClick)
            .padding(horizontal = Space.md, vertical = Space.sm)
            .testTag(tag),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(label, style = MaterialTheme.typography.titleMedium, color = color, modifier = Modifier.weight(1f))
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Space.sm),
        ) {
            if (selected) {
                Text("Current", style = MaterialTheme.typography.labelSmall, color = color)
            }
            if (onRemove != null) {
                IconButton(onClick = onRemove, modifier = Modifier.size(16.dp)) {
                    Icon(
                        Icons.Outlined.Delete,
                        contentDescription = "Remove $label",
                        tint = color,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }
        }
    }
}
