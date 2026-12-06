# Architecture overview

Daemonitor separates low-level process collection and persistence into a lightweight native Go daemon (`daemonitor-cored`) that serves all user-facing interfaces over local IPC.

```text
Operating system processes & JDK diagnostic tools (jcmd, jstat, jinfo)
                        │
                        ▼
        daemonitor-cored (Go monitoring core)
   ┌────────────────────┼────────────────────┐
   │ Discovery &        │ Bounded JVM probes │ Gradle log watcher &
   │ classification     │ & OS collectors    │ session aggregator
   └────────────────────┼────────────────────┘
                        │
          ┌─────────────┴─────────────┐
          ▼                           ▼
   SQLite (watcher.db)     Local HTTP/1.1 over IPC
   WAL mode, 0600          Unix socket (0600) / Win pipe
          │                           │
          └─────────────┬─────────────┘
                        ▼
    ┌──────────┬────────┴────────┬──────────┐
    ▼          ▼                 ▼          ▼
 Desktop      TUI               CLI        MCP
 (Compose)  (Bubble Tea)   (daemonitor-cli) (Desktop --mcp / HTTP)
```

## Core components

1. **`daemonitor-cored` (`cored/`)**:
   - Polls OS processes every `2s` (or `1s` during active sessions / `xcodebuild` runs), host metrics every `5s`, and JVM probes on a `10s` cache TTL with bounded concurrency (`2`).
   - Persists snapshots, process instances, lifecycle events, correlated Gradle builds, and observation sessions in `<appSupportDir>/watcher.db` (SQLite WAL mode).
   - Serves a local HTTP/1.1 API over a Unix domain socket (`0600`) on macOS/Linux or a per-user named pipe on Windows.
2. **Native CLI & TUI (`daemonitor-cli`)**:
   - Auto-starts `daemonitor-cored` unless `--no-autostart` is passed.
   - Communicates exclusively with `daemonitor-cored` over IPC.
3. **Desktop application (`src/` + `core/`)**:
   - Connects to `daemonitor-cored` by default (auto-starting the bundled binary inside the app bundle).
   - Retains an optional `--jvm-collector` fallback (OSHI + JDK Attach API) if explicitly requested.
   - Hosts the local read-only MCP server (stdio via `--mcp`, or localhost HTTP when enabled in Settings), querying `watcher.db` and live snapshots through `DefaultDaemonitorQueryService`.
4. **Gradle plugin (`gradle-plugin/`)**:
   - Experimental local plugin that notifies `daemonitor-cored` over its Unix socket to open/close build observation sessions and optionally projects GBOS custom values into Develocity Build Scans.

## Application and persistence boundaries

The Kotlin `:core` module contains domain, application and persistence code;
`:core-ipc` contains the Go-core client/IPC adapters. The root module composes
Desktop and MCP. The Gradle plugin is independently published. The former JVM
`:cli` module and Desktop headless mode were retired; use native `daemonitor-cli`
for terminal workflows. Desktop's explicit `--jvm-collector` fallback remains.

In Go, the monitoring service coordinates collection through ports independently
of HTTP. Collection readiness and persistence readiness are separate: a live
snapshot does not prove a durable write. Shared-core mode gives Go ownership of
process/build writes while Kotlin reads retained history; local JVM fallback
uses its own collection path. Go and Kotlin preserve the shared SQLite schema
through compatibility migrations. This is a compatibility boundary, not a single
unified migration/version protocol.

Current source and package tests must verify writer ownership, cancellation and
join-before-close behavior. Historical isolation plans describe migration steps;
they are not evidence that all proposed extractions or release checks have passed.
