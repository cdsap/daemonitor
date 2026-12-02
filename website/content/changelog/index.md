# Changelog

Published releases, installers, checksums, and release notes are maintained on [GitHub Releases](https://github.com/cdsap/daemonitor/releases).

## Recent highlights

- **`v1.4.0` & Gradle plugin `v0.1.3`**:
  - Added Bazel monitoring (`BAZEL_SERVER`, `BAZEL_WORKER`, `BAZEL_TEST`), passive BEP & JSON trace profiles, and `include_metrics` (`bazelDetails`) in MCP.
  - Added Xcode build observability (`XCODE_BUILD`, `XCODE_BUILD_SERVICE`, `XCODE_COMPILER`, `XCODE_TOOL`), macOS `proc_pid_rusage` metrics, adaptive UI layouts, and explicit/passive observation sessions (`daemonitor-cli observe` and `sessions`).
  - Added Kotlin Toolchain / Amper (`KOTLIN_TOOLCHAIN`) process classification.
  - Published the Settings Gradle plugin (`id("io.github.cdsap.daemonitor") version "0.1.3"`) to the Gradle Plugin Portal with `build/daemonitor/observation-summary.json` and Develocity GBOS custom values.
  - Hardened storage/IPC permissions (`0700` data dir, `0600` `watcher.db` and `settings.properties`), nested Bazel/JVM flag redaction, and desktop auto-updater validation.
- **Documentation website migration to Zensical**: Replaced the single-page product landing site with structured technical documentation covering Desktop, TUI, CLI, Gradle, Bazel, Xcode, Kotlin Toolchain / Amper, metrics, platform compatibility, integrations, and troubleshooting.
- **`v1.2.3`**: Added JIT compilation, code cache, class loading, safepoints, memory pools, OS activity metrics, and Gradle version/log paths in TUI Process Details.

For full release artifacts and version history, see [github.com/cdsap/daemonitor/releases](https://github.com/cdsap/daemonitor/releases).
