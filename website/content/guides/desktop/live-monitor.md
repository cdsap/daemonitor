# Live Monitor

The **Live** tab displays discovered Gradle, Bazel, Xcode, Kotlin Toolchain / Amper, and Other/Unknown build processes organized into collapsible **build-system sections**, refreshed automatically every 2 seconds from `daemonitor-cored`.

![Daemonitor Desktop Live Monitor](../../assets/screenshots/desktop/live-monitor.png){ .screenshot }

## Monitor a remote build

Save a trusted SSH alias in **Connections**, then choose it in **Live**. Start the collector on the remote machine first. The remote view is read-only. **History** and **Visual** continue to read the local database. See [SSH setup and supported routes](../ssh-connections.md).

## Build system sections

Active processes are partitioned in deterministic order (`Gradle` → `Bazel` → `Xcode` → `Kotlin Toolchain` → `Other / Unknown`), omitting empty sections:

- Each section header displays a collapse/expand toggle (`▼` / `▶`), process count (`GRADLE (3)`), and double-count-free section resource totals (`RSS` and `CPU`).
- Columns adapt automatically per section based on runtime composition:
  - **JVM sections** (`JVM_WIDE` / `JVM_COMPACT`): `Type`, `Project`, `PID`, `RSS`, `Heap used`, `YGCT (s)`, `FGCT (s)`, `CGCT (s)`, `GCT (s)`, `CPU`, `Uptime`, `Flags`.
  - **Native sections** (`NATIVE`): `Type`, `Project`, `PID`, `RSS`, `Footprint`, `Disk R`, `Disk W`, `CPU`, `Uptime`, `Flags`.
  - **Mixed sections** (`MIXED`, e.g., Bazel with JVM + native workers): `Type`, `Runtime`, `Project`, `PID`, `RSS`, `CPU`, `Threads`, `Uptime`, `Flags`.
- Keyboard `Up` / `Down` navigation traverses visible rows across expanded sections; the **Flat / Grouped** toggle applies within each section.

## Status indicator and summary tiles

At the top of the Live tab:

- **Monitoring state**: `MONITORING` (green) during healthy polling, or `DEGRADED` (amber) if a poll fails (the last successful snapshot remains visible).
- **Summary tiles**:
  1. **Processes**: Total active discovered processes.
  2. **Resident memory**: Combined RSS across active processes (`MB`).
  3. **Peak memory PID**: PID with the highest RSS; clicking this tile selects that process in the table.
  4. **Projects**: Count of distinct non-null `projectPath` values currently active.

## Table columns

| Column | Description |
|---|---|
| `Type` | Process icon and display label (indented with `▾` / `└` markers in Grouped view) |
| `Project` | Project basename (when attributable) or `—` |
| `PID` | Operating system process ID |
| `RSS` | Resident set size in `MB` |
| `Heap used` | Live JVM heap used (compact format) or `—` for native/unprobed processes |
| `YGCT (s)` | Cumulative young GC time in seconds |
| `FGCT (s)` | Cumulative full/old GC time in seconds |
| `CGCT (s)` | Cumulative concurrent GC time in seconds |
| `GCT (s)` | Cumulative total GC time in seconds |
| `CPU` | Recent CPU utilization percentage |
| `Uptime` | Live 1-second ticking wall-clock uptime (`45s`, `12m 03s`, `3h 07m`, `2d 4h`) |
| `Flags` | Threshold and context badges (see below) |

### Flags and badges

| Badge | Trigger condition |
|---|---|
| `HIGH MEM` | RSS `>= 4096 MB` |
| `CRIT MEM` | RSS `>= 8192 MB` |
| `MULTI-BUILD` | Two or more `GRADLE_WRAPPER` processes targeting the same `projectPath` |
| `AUTOMATED` | Gradle command line contains `--non-interactive`, `--console=plain`, or `--console plain` |
| `🔒` | Permission-degraded process (`workingDirectory` unavailable) |

## Flat and Grouped views

Use the **Flat / Grouped** segmented control above the table to switch layouts:

- **Flat** (default): Lists every discovered process as a top-level row.
- **Grouped**: Nests child processes beneath `GRADLE_DAEMON` and `XCODE_BUILD_SERVICE` group roots whenever a root has at least one descendant in the current snapshot.
  - Group root rows display **aggregated RSS and CPU** (root plus all non-root descendants). Xcode roots also sum measured physical footprint.
  - Descendants are indented by depth and sorted by `PID` ascending.
  - Ungrouped processes appear after grouped trees.

!!! note "Table interaction notes"
    Click any build-system section header to collapse or expand that section. Clicking any process row (or pressing `Up` / `Down`) selects that process in the [Process Inspector](process-inspector.md). Press `s` to cycle the sort column, including footprint, and `Shift+s` to reverse it. An Xcode section header adds the measured physical-footprint total. Process termination stays in the [Terminal UI](../tui/interactive-monitoring.md).

## Host context freshness

Host pressure and thermal values retain their source and observation time. A stale
value stays visibly stale; it does not become a fresh process-level measurement.
The following is a synthetic fixture, not a recording of a real host.

![Synthetic host context showing fresh pressure and stale thermal observations](../../assets/screenshots/desktop/host-context.png){ .screenshot }
