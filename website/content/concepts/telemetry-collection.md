# Telemetry collection

Daemonitor collects operating system metrics and JVM telemetry on separate cadences designed to keep monitoring overhead low even during heavy parallel builds.

## Sampling cadences

| Collector | Default cadence | Behavior |
|---|---|---|
| **Process OS metrics** | `2s` | Accelerates to `<= 1s` (`activeInterval`) while an observation session or `XCODE_BUILD` process is active; wakes immediately on `POST /v1/sessions` |
| **Host metrics** | `5s` | CPU, memory, swap, load average, plus OS-specific pressure/thermal/PSI/commit |
| **JVM heap, GC & advanced probes** | `10s` cache TTL | Bounded concurrent pool (`ProbeConcurrency = 2`, `750ms` timeout per probe) |
| **Linux PSS & VmHWM** | `5s` throttle | Reads `/proc/<pid>/smaps_rollup` and `/proc/<pid>/status` |

You can inspect active cadences and self-telemetry from the core via `GET /v1/self`.

## Operating system sampling

- Cross-platform OS metrics are collected via `gopsutil` (Go `cored`) or OSHI (Kotlin `--jvm-collector`).
- Platform-specific collectors supplement `gopsutil` where OS APIs expose richer accounting:
  - **macOS (`cgo`)**: `proc_pid_rusage(RUSAGE_INFO_V4)` for physical footprint, peak resident bytes, and disk I/O bytes; `sysctlbyname` / `notify_get_state` for host memory pressure and thermal state.
  - **Linux**: `/proc/<pid>/smaps_rollup` (`Pss`), `/proc/<pid>/status` (`VmHWM`), `/proc/<pid>/cgroup` (unified cgroup v2), and `/proc/pressure/{cpu,memory,io}` (PSI).
  - **Windows**: `psapi.dll!GetProcessMemoryInfo` (`PeakWorkingSetSize`, `PrivateUsage`) and `kernel32.dll!GlobalMemoryStatusEx` (host commit).
- **CPU percentage**: Always computed from the delta of `cpu_total_seconds_total` divided by elapsed wall-clock time between consecutive samples of the same `(pid, createTimeMs)`. On a process's first poll, `cpu_percent` is `null` (Daemonitor never reports a misleading lifetime average).

## JVM telemetry sampling

### Probe eligibility

- **Go `daemonitor-cored`**: Probes `GRADLE_DAEMON`, `KOTLIN_DAEMON`, `KOTLIN_TOOLCHAIN`, `TEST_WORKER`, `GRADLE_WORKER`, `UNKNOWN_GRADLE_WORKER`, and `JAVA_GRADLE_RELATED`. Excludes `GRADLE_WRAPPER`, all `XCODE_*` native processes, its own PID, and processes running under a different UID on Unix.
- **Kotlin `--jvm-collector`**: Probes `GRADLE_DAEMON`, `KOTLIN_DAEMON`, and `KOTLIN_TOOLCHAIN` via the JDK Attach API + JMX `MemoryMXBean` (collecting heap used/committed/max only).

### Tool discovery order (`daemonitor-cored`)

For each eligible JVM process, `daemonitor-cored` locates `jcmd`, `jstat`, and `jinfo` in order:

1. Configured `Prober.JDKDir/bin`
2. The target process's own JDK (`TargetJDKDir(pid)/bin`)
3. `JAVA_HOME/bin`
4. System `PATH`

### Probe sequence and safety

1. `jcmd <pid> GC.heap_info` (primary live heap, metaspace, memory pools; falls back to `jstat -gc <pid>`).
2. `jstat -gc <pid>` (supplemental GC counts and times: `YGC`/`YGCT`, `FGC`/`FGCT`, `CGC`/`CGCT`, `GCT`).
3. `jcmd <pid> VM.info` (active processor count).
4. `jinfo -sysprops <pid>` (strictly allowlisted keys only: `java_version`, `java_runtime_version`, `java_vendor`, `java_vm_name`, `java_vm_version`, `os_name`, `os_arch`—the full property map is never stored or logged).
5. Advanced telemetry (enabled by default): `jstat -compiler`, `jstat -class`, `jcmd Compiler.codecache`, and `jcmd PerfCounter.print`.

If any probe fails, Daemonitor records a sanitized diagnostic category (`missing_tool`, `timeout`, `permission_denied`, `stale_pid`, `parse_error`, `unsupported_jdk`, `probe_error`) without exposing raw stdout/stderr or sensitive system properties.
