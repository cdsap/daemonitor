# Desktop application

The Daemonitor Desktop application is a graphical interface (`1180×760` default window) for inspecting build-related processes running on your machine. Its primary process monitoring views are:

- **[Live Monitor](live-monitor.md)**: Real-time process table with build-system sections, Flat and Grouped parent hierarchy views, summary tiles, and status badges.
- **[Process Inspector](process-inspector.md)**: Right-hand split panel showing OS, JVM, GC, and I/O attributes, direct child processes, and live Gradle daemon log tailing.
- **[Resource timelines](visual-timelines.md)**: Multi-series `RSS & Heap` chart with clickable legend chips for inspecting per-process and aggregate memory evolution.
- **[Settings](settings.md)**: Appearance theme, local SQLite retention, optional local MCP HTTP server, and application updates.

The Desktop application also includes a **Build History** view, which provides build-associated context for recorded process measurements where supported. See [Build History](build-history.md) under Advanced usage for details.

<video class="dm-video" autoplay loop muted playsinline controls poster="../../assets/screenshots/desktop/live-monitor.png" aria-label="Daemonitor Desktop application walkthrough showing Live Monitor, Resource timelines, and Build History">
  <source src="../../assets/videos/desktop-walkthrough.mp4" type="video/mp4">
</video>

## Launch modes and header controls

The Desktop binary attaches to `daemonitor-cored` by default (auto-starting the bundled binary) and supports additional launch flags:

| Flag | Effect |
|---|---|
| `--headless` | Launch the Kotlin headless terminal monitor instead of the GUI |
| `--mcp` | Run the read-only MCP server over stdio |
| `--db PATH` | Override the SQLite database path |
| `--core-socket PATH` | Override the `daemonitor-cored` IPC socket path |
| `--jvm-collector` | Bypass `daemonitor-cored` and use the in-process OSHI + JDK Attach collector |

In the Desktop header bar:

- **MCP status icon**: Indicates whether the local MCP HTTP server is `Stopped`, `Starting`, `Running`, or `Failed`.
- **Switch to headless mode**: Launches the headless terminal monitor and exits the GUI.
- **`LOCAL` indicator**: Confirms process monitoring and storage stay local.
- **Version indicator**: Displays `v<version> · <commit>`.

!!! note "Read-only interface"
    The Desktop application is strictly read-only and does not terminate processes. Use the [Terminal UI](../tui/process-details-and-termination.md) if you need interactive process termination.
