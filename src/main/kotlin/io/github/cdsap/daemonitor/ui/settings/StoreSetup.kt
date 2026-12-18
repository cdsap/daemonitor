package io.github.cdsap.daemonitor.ui.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

/** Null outside the sandboxed desktop. */
internal val LocalJvmAccess = compositionLocalOf<GradleAccess?> { null }

@Composable
internal fun StoreSetup(
    jvm: GradleAccess,
    logs: GradleAccess,
    onJvm: () -> Unit,
    onLogs: () -> Unit,
    onDismiss: () -> Unit,
) {
    if (jvm.connected && logs.connected) return
    Surface(
        color = MaterialTheme.colorScheme.secondaryContainer,
        shape = MaterialTheme.shapes.medium,
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
    ) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
            Text("Optional monitoring", style = MaterialTheme.typography.titleSmall)
            Text(
                "CPU and resident memory work without setup. Folder access is read-only and stays on this Mac. " +
                    "Files may contain command lines. Manage access in Settings → Data Sources.",
                style = MaterialTheme.typography.bodySmall,
            )
            if (!jvm.connected) {
                Text("For GC, metaspace and G1 heap estimates, choose hsperfdata_${System.getProperty("user.name")}.",
                    style = MaterialTheme.typography.bodySmall)
            }
            if (!logs.connected) {
                Text("For Gradle build history, choose ~/.gradle/daemon.", style = MaterialTheme.typography.bodySmall)
            }
            if (!jvm.connected && jvm.status != "JVM monitoring off") {
                Text(jvm.status, style = MaterialTheme.typography.labelMedium)
            }
            if (!logs.connected && logs.status != "Gradle logs disconnected") {
                Text(logs.status, style = MaterialTheme.typography.labelMedium)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (!jvm.connected) OutlinedButton(onClick = onJvm, enabled = jvm.ready) { Text("Choose JVM folder") }
                if (!logs.connected) OutlinedButton(onClick = onLogs, enabled = logs.ready) { Text("Choose Gradle logs") }
                TextButton(onClick = onDismiss) { Text("Dismiss") }
            }
        }
    }
}
