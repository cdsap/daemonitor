package io.github.cdsap.daemonitor.ui.live

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.platform.testTag
import io.github.cdsap.daemonitor.remote.HostPhase
import io.github.cdsap.daemonitor.remote.HostTarget
import io.github.cdsap.daemonitor.remote.HostUiState

@Composable
fun HostBar(
    state: HostUiState,
    onSelect: (HostTarget) -> Unit,
    onAddAlias: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    var draft by rememberSaveable { mutableStateOf("") }
    Row(
        modifier = modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp).testTag("host-bar"),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        HostChip("This machine", state.target == HostTarget.ThisMachine, "host-local") {
            onSelect(HostTarget.ThisMachine)
        }
        state.aliases.forEach { alias ->
            HostChip(alias, state.target == HostTarget.Remote(alias), "host-$alias") {
                onSelect(HostTarget.Remote(alias))
            }
        }
        OutlinedTextField(
            value = draft,
            onValueChange = { draft = it },
            singleLine = true,
            modifier = Modifier.testTag("host-alias-field"),
            label = { Text("SSH alias") },
        )
        TextButton(
            onClick = {
                onAddAlias(draft)
                draft = ""
            },
            modifier = Modifier.testTag("host-alias-add"),
        ) { Text("Save alias") }
        Text(
            hostStatus(state),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.testTag("host-status"),
        )
    }
}

@Composable
private fun HostChip(label: String, selected: Boolean, tag: String, onClick: () -> Unit) {
    TextButton(onClick = onClick, modifier = Modifier.testTag(tag)) {
        Text(if (selected) "$label · selected" else label)
    }
}

fun hostStatus(state: HostUiState): String = when (state.phase) {
    HostPhase.Ready -> if (state.target is HostTarget.Remote) "remote read-only" else "local"
    HostPhase.Connecting -> "connecting"
    HostPhase.Stale -> state.message ?: "stale"
    HostPhase.Failed -> state.message ?: "connection failed"
}
