# Changelog

Published releases, installers, checksums, and release notes are maintained on [GitHub Releases](https://github.com/cdsap/daemonitor/releases).

<!-- release:start -->

## [v1.5.1](https://github.com/cdsap/daemonitor/releases/tag/v1.5.1)

Daemonitor 1.5.1 adds memory readings for native Bazel actions on Linux and shows build phase timings alongside sampled RSS in headless monitoring.

### Bazel monitoring

- On Linux, follow native compiler and linker processes through sandbox wrappers to the owning Bazel server. Missing RSS samples remain unavailable.
- Compare build phase timings with memory samples when Bazel profile data is available.

### Packaging

- Windows release checks now handle ZIP entries with backslashes in their paths.
- The Mac App Store candidate runs a sandboxed, read-only collector. It keeps its data separate from the direct download and disables features such as SSH, JVM attach diagnostics and process termination. The direct download retains those features.

## [v1.5.0](https://github.com/cdsap/daemonitor/releases/tag/v1.5.0)

Daemonitor 1.5.0 adds read-only SSH monitoring, process lifecycle timelines, and diagnostics across the CLI, terminal UI, and desktop app.

### SSH monitoring

- Use `daemonitor-cli --host <alias> ps` or `daemonitor-cli --host <alias> top` to inspect a running core over SSH. In the desktop app, save the alias in **Connections**, then select it in **Live**.
- SSH uses a trusted host key and non-interactive authentication. Start the core on the remote machine first. Run observation sessions and process-control actions locally on the machine they apply to. Desktop History and the standalone Visual tab continue to use the local database.
- Upgrade the client and remote core together. The real-host verification covered a macOS arm64 client and a Linux arm64 VM. Windows SSH and the reverse Linux-to-macOS route remain unsupported.

[SSH setup and troubleshooting](https://cdsap.github.io/daemonitor/guides/ssh-connections/)

### Lifecycle and diagnostics

- Lifecycle timelines use process start time alongside PID to distinguish reused PIDs. Gaps and unknown exit times remain visible when observations are missing.
- Diagnostics report rule assessments and the evidence behind them, including memory and host CPU context where samples are available. Treat detections as signals to investigate. Rules report insufficient data when the required inputs are missing.

### Build-system monitoring

- **Bazel:** Build History reads existing BEP output and default trace profiles. BEP discovery recognizes supported flags in applicable workspace and user `.bazelrc` sections. Retained detail can show phase timings, critical path, tests, and abort reasons.
- **Xcode:** Grouped build-service rows sum measured physical footprint across their compiler and tool descendants. Desktop Visual and TUI details can show native footprint history alongside RSS when samples are available.
- **Kotlin:** Gradle observation totals include a Kotlin compiler daemon when its logged compile window overlaps the session and identifies the session project. Standalone Kotlin Toolchain and Amper processes remain visible as their own build system.

### Verification scope

The release evidence includes a real-workload diagnostic review, paired Gradle/Java measurements, SSH query measurements on the verified VM route, and a local macOS Bazel comparison. Local macOS arm64 smoke tests on the evidence merge covered the packaged CLI and TUI, the desktop app's bundled collector and shared storage, and 85 Compose UI tests. Live desktop click-through was outside that verification.

Matched Kotlin-worker, native Xcode, high-process-count, and eight-hour soak measurements, plus Bazel SSH and Desktop benchmark runs, remain open in [#749](https://github.com/cdsap/daemonitor/issues/749).

[Release evidence](https://github.com/cdsap/daemonitor/blob/v1.5.0/docs/release/1.5.0-evidence.md)

<!-- release:end -->

## [v1.4.1](https://github.com/cdsap/daemonitor/releases/tag/v1.4.1)

This release fixed session closure after long builds and improved Xcode grouping. Desktop gained saved Xcode session metrics and native macOS disk rates. Desktop and the terminal monitor show host pressure and thermal state, and distinguish missing measurements from zero.

## Earlier highlights

- **`v1.4.0` & Gradle plugin `v0.1.3`**:
  - Added Bazel monitoring (`BAZEL_SERVER`, `BAZEL_WORKER`, `BAZEL_TEST`), passive BEP & JSON trace profiles, and `include_metrics` (`bazelDetails`) in MCP.
  - Added Xcode process monitoring (`XCODE_BUILD`, `XCODE_BUILD_SERVICE`, `XCODE_COMPILER`, `XCODE_TOOL`), macOS `proc_pid_rusage` metrics, adaptive UI layouts, and explicit/passive observation sessions (`daemonitor-cli observe` and `sessions`).
  - Added Kotlin Toolchain / Amper (`KOTLIN_TOOLCHAIN`) process classification.
  - Published the Settings Gradle plugin (`id("io.github.cdsap.daemonitor") version "0.1.3"`) to the Gradle Plugin Portal with `build/daemonitor/observation-summary.json` and Develocity GBOS custom values.
  - Hardened storage/IPC permissions (`0700` data dir, `0600` `watcher.db` and `settings.properties`), nested Bazel/JVM flag redaction, and desktop auto-updater validation.
- **Documentation website migration to Zensical**: Replaced the single-page product landing site with structured technical documentation covering Desktop, TUI, CLI, Gradle, Bazel, Xcode, Kotlin Toolchain / Amper, metrics, platform compatibility, integrations, and troubleshooting.
- **`v1.2.3`**: Added JIT compilation, code cache, class loading, safepoints, memory pools, OS activity metrics, and Gradle version/log paths in TUI Process Details.

For full release artifacts and version history, see [github.com/cdsap/daemonitor/releases](https://github.com/cdsap/daemonitor/releases).
