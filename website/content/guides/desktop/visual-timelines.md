# Resource timelines

The **Visual** tab plots individual and aggregate process resource consumption over a sliding window, helping you inspect RSS evolution, JVM heap behavior, configured `-Xmx` limits, and related process metrics across active workloads.

![Daemonitor Desktop Visual tab showing RSS and Heap timelines](../../assets/screenshots/desktop/process-visual.png){ .screenshot }

## Summary tiles

Four summary tiles appear above the chart:

1. **Processes**: Active process count in the latest snapshot.
2. **RSS total**: Combined resident memory across all active processes.
3. **Selected heap used**: Live heap used for the currently highlighted process (defaults to the highest-RSS process; updates when you click a process legend chip).
4. **Selected heap limit**: Configured `-Xmx` limit for the selected process.

## RSS & Heap chart

The `RSS & Heap` chart plots aggregate and per-process line series with an interactive hover crosshair and tooltip:

- **Default aggregate series**:
  - `Total RSS` (solid line with semi-transparent area fill)
  - `Total heap used` (solid line)
  - `Total heap limit` (dashed line)
- **Default per-process series** (ordered by live RSS descending, including recently exited PIDs seen in the window):
  - `<label> · RSS`
  - `<label> · Heap used` (when live heap is available)
  - `<label> · Heap limit` (dashed, when `-Xmx` is configured)
- **Optional per-process series** (hidden by default; click legend chips to toggle):
  - `Physical footprint`, when the selected window contains footprint samples. Enable it to compare a native process such as an Xcode compiler with its RSS over the same window.
  - `Threads`, `Read`, `Write`, `Page faults`, `Context switches`, `Open files`, `Metaspace`, `Young GC`, `Old GC`.

## Window and refresh behavior

- `LiveViewModel` buffers up to **90 poll samples** (~3 minutes at 2-second intervals).
- While the Visual tab is active, the view refreshes its snapshot every **30 seconds** over a **30-second sliding window**.
- At least one series must remain visible when toggling legend chips.

## Build system filtering

When more than one build system is active concurrently, the Visual tab displays a filter chip bar (`All` plus one chip per active build system—such as `Gradle`, `Bazel`, `Xcode`, or `Kotlin Toolchain`). Selecting a build system filters the chart series, aggregate `Total RSS`, and available PIDs (automatically resetting to `All` if that build system exits).

For selected non-JVM processes, the summary strip displays **Footprint** in place of JVM Heap / Limit.

## Native disk counter rates

Disk read/write rates stay separate from logical I/O. A rate requires adjacent
available counters from the same process incarnation and a valid elapsed time.
The first observation, unavailable counters and resets leave gaps. This capture
uses synthetic counters and process identities only.

![Synthetic Xcode disk read and write rates in the Visual I/O mode](../../assets/screenshots/desktop/process-io-1.4.1.png){ .screenshot }
