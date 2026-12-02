# Configuration

Daemonitor is configured through CLI flags, `daemonitor-cored` startup flags, Desktop `settings.properties`, environment variables, and (for the Gradle plugin) Gradle project properties.

## `daemonitor-cored` flags

| Flag | Default | Description |
|---|---|---|
| `-socket` | OS default IPC path | Unix domain socket path (macOS/Linux) or Windows named pipe |
| `-db` | `<appSupportDir>/watcher.db` | SQLite database file path |
| `-interval` | `2s` | Baseline process polling interval (accelerates to `<= 1s` during active sessions or `xcodebuild`) |
| `-retention` | `24h` | Retention window for Go `daemonitor-cored` periodic purge (runs every `30s`) |
| `-gradle-user-home` | `$GRADLE_USER_HOME` or `~/.gradle` | Gradle user home scanned for `daemon/<version>/daemon-<pid>.out.log` |

## Desktop `settings.properties`

Located at `<appSupportDir>/settings.properties`:

| Key | Default | Range / Values | Description |
|---|---|---|---|
| `appearance` | `SYSTEM` | `SYSTEM`, `LIGHT`, `DARK` | Desktop UI color theme |
| `retentionDays` | `15` | `1..90` | SQLite retention window (days); purged on startup and on change |
| `mcpEnabled` | `false` | `true`, `false` | Enables the local read-only MCP HTTP server on `127.0.0.1` |
| `mcpPort` | `17333` | `1..65535` | Localhost TCP port for MCP HTTP |
| `mcpToken` | Auto-generated | 32-byte URL-safe Base64 | Bearer / `X-Daemonitor-MCP-Token` auth token |

## Environment variables

| Variable | Effect |
|---|---|
| `NO_COLOR` | Any non-empty value disables ANSI colors in `daemonitor-cli` |
| `GRADLE_USER_HOME` | Overrides `~/.gradle` when locating Gradle daemon logs |
| `JAVA_HOME` | Used as a fallback search path for `jcmd`, `jstat`, and `jinfo` when probing JVM processes |
| `XDG_DATA_HOME` | Overrides `~/.local/share` for `<appSupportDir>` on Linux |
| `LOCALAPPDATA` | Base directory for `<appSupportDir>` on Windows |

## Gradle plugin properties

Configured via Gradle project properties (`-P...` or `gradle.properties`) when `id("io.github.cdsap.daemonitor")` is applied in `settings.gradle.kts`:

| Property | Default | Description |
|---|---|---|
| `daemonitor.gbos.enabled` | `true` | Enables `build/daemonitor/observation-summary.json` and Develocity GBOS projection |
| `daemonitor.cored.socket` | Default `daemonitor-cored` local socket | Override Unix-domain socket path for `daemonitor-cored` |
