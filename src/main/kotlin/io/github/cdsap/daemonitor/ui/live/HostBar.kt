package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AssistChip
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import io.github.cdsap.daemonitor.remote.HostPhase
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.HostUiState
import io.github.cdsap.daemonitor.ui.common.LocalAccentColors
import io.github.cdsap.daemonitor.ui.common.Pill
import io.github.cdsap.daemonitor.ui.common.Radius
import io.github.cdsap.daemonitor.ui.common.Space

/** Compact switcher for the connections already saved. Adding an alias happens on Connections. */
@Composable
fun HostSelector(
    state: HostUiState,
    onSelect: (HostTarget) -> Unit,
    modifier: Modifier = Modifier,
) {
    var expanded by remember { mutableStateOf(false) }
    val label = when (val target = state.target) {
        HostTarget.ThisMachine -> "This machine"
        is HostTarget.Remote -> target.alias
    }
    Column(modifier = modifier.padding(horizontal = Space.lg, vertical = Space.sm).testTag("host-selector-row")) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Space.sm),
        ) {
            Box {
                AssistChip(
                    onClick = { expanded = true },
                    label = { Text(label) },
                    shape = RoundedCornerShape(Radius.sm),
                    modifier = Modifier.testTag("host-selector"),
                )
                DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
                    HostChoice("This machine", "host-local") {
                        expanded = false
                        onSelect(HostTarget.ThisMachine)
                    }
                    state.aliases.forEach { alias ->
                        HostChoice(alias, "host-$alias") {
                            expanded = false
                            onSelect(HostTarget.Remote(alias))
                        }
                    }
                }
            }
            HostStatusPill(state)
        }
        val failure = state.message?.takeIf { state.phase == HostPhase.Failed || state.phase == HostPhase.Stale }
        if (failure != null) {
            Text(
                failure,
                style = MaterialTheme.typography.bodySmall,
                color = LocalAccentColors.current.danger,
                modifier = Modifier.padding(top = Space.xs).testTag("host-failure"),
            )
        }
    }
}

@Composable
private fun HostChoice(label: String, tag: String, onClick: () -> Unit) {
    DropdownMenuItem(
        text = { Text(label) },
        onClick = onClick,
        modifier = Modifier.testTag(tag),
    )
}

@Composable
private fun HostStatusPill(state: HostUiState) {
    val accents = LocalAccentColors.current
    val (fg, bg) = when (state.phase) {
        HostPhase.Ready -> accents.success to accents.successBg
        HostPhase.Connecting -> accents.warn to accents.warnBg
        HostPhase.Failed, HostPhase.Stale -> accents.danger to accents.dangerBg
    }
    Pill(hostStatus(state), fg, bg, modifier = Modifier.testTag("host-status"))
}

fun hostStatus(state: HostUiState): String = when (state.phase) {
    HostPhase.Ready -> if (state.target is HostTarget.Remote) "remote read-only" else "local"
    HostPhase.Connecting -> "connecting"
    HostPhase.Stale -> state.message ?: "stale"
    HostPhase.Failed -> state.message ?: "connection failed"
}
