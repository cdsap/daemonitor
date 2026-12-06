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
- **macOS native metrics**: `physical_footprint_bytes`, `peak_resident_bytes`, disk I/O bytes, host memory pressure, and thermal state use macOS system calls through `purego`, including release builds with `CGO_ENABLED=0`. Missing system symbols or failed probes still produce explicit unavailable states. Logical process I/O remains unsupported on macOS.
- **Linux cgroup and PSS metrics**: Cgroup v2 resource metrics read `/proc/<pid>/cgroup` and `/sys/fs/cgroup`; proportional set size (`proportional_bytes`) reads `/proc/<pid>/smaps_rollup` and requires read permission on that file.
- **Windows I/O and descriptor metrics**: Windows exposes handle counts (`process.handles.count`) instead of POSIX file descriptors, and does not provide separate storage-only disk I/O counters or minor/major page fault splits.

For the complete per-metric breakdown, see [Platform compatibility](../reference/platform-compatibility.md).

The table describes configured release artifacts, not proof of native testing
for every architecture. Intel macOS has a native CLI archive but no configured
Desktop installer. Windows ARM64 has no configured release artifact. Xcode
observation requires a native macOS host; cross-compilation and containers do
not establish Xcode runtime coverage.

The native CLI requires no JDK. JVM diagnostics require compatible JDK tools and
process access; native processes do not expose JVM heap or GC metrics. Desktop
defaults to the Go collector and retains its explicit `--jvm-collector` fallback.
Use the native CLI/TUI for terminal monitoring; the former JVM CLI and Desktop
headless launchers are retired.
