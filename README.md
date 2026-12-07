<p align="center">
  <img src="icons/daemonitor.png" width="128" alt="Daemonitor icon">
</p>

# Daemonitor

> Local process monitoring and runtime diagnostics for Gradle, Bazel, Kotlin Toolchain, and Xcode (iOS / macOS) build-related processes.

Daemonitor is an open-source utility for inspecting build-related processes running on your machine: Gradle daemons, wrappers, Kotlin daemons, and Gradle workers; Bazel servers, persistent workers, and tests; Kotlin Toolchain / Amper CLI processes; and Xcode build processes (`xcodebuild`, `SWBBuildService`, Swift/Clang compilers, and build tools). Use the **desktop app**, interactive **Terminal UI (TUI)**, or **CLI** to inspect operating system resource consumption and JVM behavior locally (including over SSH).

Everything stays local. Command lines and logs are redacted before storage. The only outbound
network use is GitHub Releases update checks and installer downloads you approve.

[![CI](https://github.com/cdsap/daemonitor/actions/workflows/ci.yml/badge.svg)](https://github.com/cdsap/daemonitor/actions/workflows/ci.yml)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue)

**Documentation:** <https://cdsap.github.io/daemonitor/> · **CLI reference:** <https://cdsap.github.io/daemonitor/reference/cli-commands/>


