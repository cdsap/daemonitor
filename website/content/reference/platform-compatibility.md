# Platform compatibility reference

This matrix describes the native Go collector, derived from `cored/internal/platform/`
(`collector_darwin.go`, `collector_linux.go`, `collector_windows.go`,
`darwin_rusage.go`, `darwin_host.go`) and `cored/internal/poll/`. Desktop's explicit
JVM fallback may expose a different subset. Collection support does not guarantee
that every Desktop/TUI view presents the metric.

Legend:

- **Supported**: Collected unconditionally when process access is permitted.
- **Conditional**: Requires JDK tools (`jcmd`/`jstat`/`jinfo`), process permissions, or OS feature availability (such as cgroup v2 or `/proc/pressure`).
- **Not supported**: OS does not expose an equivalent metric; value is always `null`.
- **Not applicable**: Only applies to a specific runtime or OS.

## Process metrics compatibility

| Metric | macOS | Linux | Windows | Runtime | Notes |
|---|---|---|---|---|---|
| RSS (`rss_memory_mb` / `resident_bytes`) | Supported | Supported | Supported | All | Working Set on Windows |
| Virtual memory (`virtual_bytes`) | Supported | Supported | Supported | All | |
| Swap memory (`swap_bytes`) | Supported | Supported | Supported | All | When exposed by OS |
| Physical footprint (`physical_footprint_bytes`) | Supported | Not supported | Not supported | All | macOS `proc_pid_rusage` via purego, including `CGO_ENABLED=0` |
| Peak resident (`peak_resident_bytes`) | Supported | Supported (`5s` cadence) | Supported | All | macOS: lifetime max physical footprint (not peak RSS); Linux: `VmHWM`; Windows: `PeakWorkingSetSize` |
| Proportional set size (`proportional_bytes`) | Not supported | Conditional (`/proc/<pid>/smaps_rollup`, `5s`) | Not supported | All | Requires read permission on `smaps_rollup` |
| Private committed (`private_committed_bytes`) | Not supported | Not supported | Supported | All | `GetProcessMemoryInfo` `PrivateUsage` |
| CPU time & derived CPU % | Supported | Supported | Supported | All | `null` on first poll |
| Thread count (`thread_count`) | Supported | Supported | Supported | All | |
| Logical I/O bytes (`read_bytes` / `write_bytes`) | Not supported | Supported | Supported | All | Explicitly nulled on macOS |
| Disk I/O bytes (`disk_read_bytes` / `disk_write_bytes`) | Supported | Supported | Not supported | All | macOS uses purego; nulled on Windows (`GetProcessIoCounters` lacks storage-only split) |
| I/O operations (`read_operations` / `write_operations`) | Supported | Supported | Supported | All | |
| Minor / major page faults | Supported | Supported | Not supported | All | Windows reports combined total only |
| Voluntary / involuntary context switches | Supported | Supported | Supported | All | |
| Open file descriptors (`open_file_descriptors`) | Supported | Supported | Not supported | All | Windows exposes `process.handles.count` instead |
| Cgroup v2 resource metrics (`resource.*`) | Not applicable | Conditional (cgroup v2) | Not applicable | All | Reads `/proc/<pid>/cgroup` & `/sys/fs/cgroup` |
| JVM heap, metaspace, GC, JIT, code cache, classes, safepoints | Conditional (JDK tools + same UID) | Conditional (JDK tools + same UID) | Conditional (JDK tools) | JVM only | Requires `jcmd`/`jstat`/`jinfo`; skipped for `GRADLE_WRAPPER` and `XCODE_*` |

## Host metrics compatibility

| Host metric | macOS | Linux | Windows |
|---|---|---|---|
| CPU %, memory, swap, load average | Supported | Supported | Supported |
| Memory pressure & thermal state | Supported (purego; probe may fail) | Not supported | Not supported |
| PSI (`psi_cpu`, `psi_memory`, `psi_io`) | Not supported | Conditional (kernel PSI enabled) | Not supported |
| Commit used / limit | Not supported | Not supported | Supported |

## Inspecting live capabilities on your machine

Run `daemonitor-cli metrics list` (or query `GET /v1/capabilities`) to see the exact capability status reported on your current host.

Capabilities describe support; inspect each value's availability, source and
sample time as well. A failed or stale probe is not a measured zero. macOS
system symbol loading can report `tool_unavailable`; a failed native call can
report `probe_failed`. See [platform requirements](../getting-started/platform-requirements.md)
for release architectures and runtime restrictions.
