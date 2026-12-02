# Platform requirements

Daemonitor runs on macOS, Linux, and Windows. Operating system metric availability varies by platform because each OS exposes different kernel accounting primitives.

## Supported operating systems and architectures

| OS | Desktop installer | Native CLI (`daemonitor-cli`) | IPC transport |
|---|---|---|---|
| **macOS** | Apple Silicon (`arm64`, `.dmg`) | `arm64`, `x64` | Unix domain socket (`0600`) |
| **Linux** | `x64` (`.deb`) | `x64`, `arm64` | Unix domain socket (`0600`) |
| **Windows** | `x64` (`.msi`) | `x64` | Per-user named pipe (`\\.\pipe\daemonitor-core-<UserSID>`) |

## Build system platform support

| Build system | macOS | Linux | Windows |
|---|---|---|---|
| **Gradle** | Supported | Supported | Supported |
| **Bazel** | Supported | Supported | Supported |
| **Xcode** | Supported | Not applicable | Not applicable |
| **Kotlin Toolchain / Amper** | Supported | Supported | Supported |

## Permissions and restrictions

- **Same-user process visibility**: On Unix systems, Daemonitor's JVM probes (`jcmd`, `jstat`, `jinfo`) and the Kotlin JVM fallback collector only inspect processes running under the same effective UID.
- **macOS native metrics**: `physical_footprint_bytes`, `peak_resident_bytes`, disk I/O bytes, host memory pressure, and thermal state rely on `proc_pid_rusage` and macOS system calls compiled with `cgo`. Builds without `cgo` (`darwin && !cgo`) degrade those fields to `tool_unavailable`.
- **Linux cgroup and PSS metrics**: Cgroup v2 resource metrics read `/proc/<pid>/cgroup` and `/sys/fs/cgroup`; proportional set size (`proportional_bytes`) reads `/proc/<pid>/smaps_rollup` and requires read permission on that file.
- **Windows I/O and descriptor metrics**: Windows exposes handle counts (`process.handles.count`) instead of POSIX file descriptors, and does not provide separate storage-only disk I/O counters or minor/major page fault splits.

For the complete per-metric breakdown, see [Platform compatibility](../reference/platform-compatibility.md).
