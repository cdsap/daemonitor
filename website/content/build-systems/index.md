# Build systems

Daemonitor monitors build processes across multiple build ecosystems by classifying running OS processes from their executable paths, command-line signatures, and (for Xcode children) process ancestry.

## Supported build systems

| Build system | Runtime | Recognized process types | Hierarchy root / owner | Build history / sessions |
|---|---|---|---|---|
| **[Gradle](gradle.md)** | JVM | `GRADLE_DAEMON`, `GRADLE_WRAPPER`, `KOTLIN_DAEMON`, `TEST_WORKER`, `GRADLE_WORKER`, `UNKNOWN_GRADLE_WORKER`, `JAVA_GRADLE_RELATED` | `GRADLE_DAEMON` | Passive daemon-log correlation, AI agent attribution, explicit `observe` sessions |
| **[Bazel](bazel/index.md)** | JVM & Native | `BAZEL_SERVER`, `BAZEL_WORKER`, `BAZEL_TEST` (plus Bazel-owned `KOTLIN_DAEMON` and sandboxed action subtree rollups) | `BAZEL_SERVER` | Passive BEP & JSON trace profiles, incarnation-scoped build windows |
| **[Xcode](xcode.md)** | Native | `XCODE_BUILD`, `XCODE_BUILD_SERVICE`, `XCODE_COMPILER`, `XCODE_TOOL` | `XCODE_BUILD_SERVICE` | Passive `xcodebuild` sessions and explicit `observe` sessions |
| **[Kotlin Toolchain / Amper](kotlin-toolchain.md)** | JVM | `KOTLIN_TOOLCHAIN` | None | Live and historical process samples |

## Runtime behavior differences

Daemonitor treats JVM and native build processes differently across collection and presentation:

- **JVM processes** (Gradle and Kotlin Toolchain) parse `-Xmx`, `-Xms`, and `-XX:+Use*GC` from command-line arguments and are eligible for bounded live JVM probes (`jcmd`, `jstat`, `jinfo`), except `GRADLE_WRAPPER` which is skipped by live heap probing.
- **Native processes** (`XCODE_*`) bypass JVM argument parsing and JVM probes, focusing on OS memory (`rss_memory_mb`, `physical_footprint_bytes`, `peak_resident_bytes`), disk I/O, threads, and CPU.
- Both the Desktop Process Inspector and the TUI automatically adapt their columns and detail panels based on whether JVM, native, or mixed workloads are active.

See [Process types](../reference/process-types.md) for the exact classification rules and precedence order.
