# Daemonitor

Daemonitor is an open-source tool for monitoring and analyzing build processes. It provides operating system resource measurements and JVM telemetry for Gradle, Bazel, Xcode, and Kotlin Toolchain workloads through a Desktop application, an interactive terminal interface (TUI), and a non-interactive command-line interface (CLI).
{: .dm-lead }

<div class="dm-actions" markdown>
[Get started](getting-started/quick-start.md){ .md-button .md-button--primary }
[Install Daemonitor](getting-started/installation.md){ .md-button }
[CLI reference](reference/cli-commands.md){ .md-button }
</div>

All interfaces share a local monitoring core (`daemonitor-cored`) and a local SQLite database (`watcher.db`), keeping process snapshots, build history, and telemetry on your machine with no external analytics or tracking.

![Daemonitor Desktop Live Monitor showing build processes, memory metrics, and daemon log tailing](assets/screenshots/desktop/live-monitor.png){ .screenshot }

## Installation

=== "Homebrew (macOS & Linux)"

    ```bash
    brew tap cdsap/tap
    brew trust cdsap/tap  # Homebrew 7+
    brew install daemonitor-cli
    ```

=== "Quick start (CLI & TUI)"

    ```bash
    # Launch the interactive Terminal UI (auto-starts daemonitor-cored)
    daemonitor-cli

    # One-shot detailed snapshot
    daemonitor-cli ps --details

    # Observe a build command and print a session summary
    daemonitor-cli observe -- ./gradlew test
    ```

=== "Desktop installers"

    Download signed/packaged installers for macOS (`.dmg`), Linux (`.deb`), or Windows (`.msi`) from [GitHub Releases](https://github.com/cdsap/daemonitor/releases/latest).

See [Installation](getting-started/installation.md) for all platforms and [Quick start](getting-started/quick-start.md) for full walkthroughs.

## Highlights

- **Live process monitoring**: Polls OS and JVM metrics every `2s` (accelerating to `1s` during active observation sessions or `xcodebuild` runs).
- **Build-system-aware classification**: Classifies processes across `BuildSystem`, `Runtime`, `Toolchain`, and `ProcessType` for Gradle, Bazel (Java, Kotlin, Swift/native), Xcode, and Kotlin Toolchain / Amper workloads.
- **JVM and native telemetry**: Collects OS RSS, physical footprint, disk I/O, threads, context switches, page faults, and—for eligible JVM processes—live heap, metaspace, GC timings, JIT compilation, code cache, class loading, and safepoints.
- **Process hierarchy and aggregation**: Groups child workers and compilers under `GRADLE_DAEMON`, `XCODE_BUILD_SERVICE`, and `BAZEL_SERVER` roots with PID-reuse protection and double-counting prevention.
- **Historical analysis and observation sessions**: Correlates Gradle daemon logs into build history with IDE/terminal/coding-agent attribution, ingests Bazel BEP/JSON profiles, and records explicit or passive observation sessions.

## Interfaces

<div class="grid cards" markdown>

-   **Desktop application**

    ---

    Collapsible build-system sections, Process Inspector with daemon log tailing, `RSS & Heap` visual timelines, Build History, and Settings.

    [Desktop guide →](guides/desktop/index.md)

-   **Interactive Terminal UI (TUI)**

    ---

    Native Bubble Tea terminal dashboard with per-section adaptive columns, parent grouping, sorting, process details, and safe process termination.

    [Terminal UI guide →](guides/tui/interactive-monitoring.md)

-   **Non-interactive CLI**

    ---

    Scriptable `ps`, `history`, `builds`, `logs`, `metrics`, `events`, `host`, `export`, `observe`, and `sessions` commands (`plain`, `json`, `jsonl`, `csv`).

    [CLI guide →](guides/cli/listing-and-inspecting.md)

</div>

![Daemonitor Terminal UI showing live build processes, OS activity, and JVM memory pools](assets/screenshots/tui/cli-monitor.png){ .screenshot }

## Supported build systems

| Build system | Runtime | Discovery & telemetry | Build history / sessions |
|---|---|---|---|
| **[Gradle](build-systems/gradle.md)** | <span class="dm-badge">JVM</span> | Daemons, wrappers, workers, test workers, Kotlin daemons; full OS + JVM telemetry | Passive daemon-log correlation, AI agent attribution, explicit `observe` sessions |
| **[Bazel](build-systems/bazel/index.md)** | <span class="dm-badge">JVM</span> <span class="dm-badge dm-badge--native">Native</span> | Bazel server (embedded JDK), Java/Kotlin/Swift persistent workers, JVM & native tests, sandboxed action subtree rollups | Passive BEP & JSON trace profile ingestion, incarnation-scoped build windows |
| **[Xcode](build-systems/xcode.md)** | <span class="dm-badge dm-badge--native">Native</span> | `xcodebuild`, `SWBBuildService`/`XCBBuildService`, `swiftc`/`clang`, build tools, ancestor-verified children | Passive `xcodebuild` sessions and explicit `observe` sessions |
| **[Kotlin Toolchain / Amper](build-systems/kotlin-toolchain.md)** | <span class="dm-badge">JVM</span> | `org.jetbrains.amper.cli.MainKt`; full OS + JVM telemetry | Live & historical process samples |

See [Build systems overview](build-systems/index.md) for process classification details.

## Integrations

<div class="grid cards" markdown>

-   **Gradle plugin**

    ---

    Settings plugin (`id("io.github.cdsap.daemonitor")`) that marks each Gradle build as an observation session, writes `build/daemonitor/observation-summary.json`, and projects GBOS metrics.

    [Gradle plugin guide →](integrations/gradle-plugin.md)

-   **Develocity**

    ---

    Projects GBOS build observation custom values into Develocity Build Scans when the Gradle plugin is applied.

    [Develocity integration →](integrations/develocity.md)

-   **MCP**

    ---

    Local read-only Model Context Protocol server (stdio via `--mcp` or localhost HTTP) exposing live processes and build history to coding assistants.

    [MCP integration →](integrations/mcp.md)

</div>
