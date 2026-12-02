# Installation

Daemonitor is distributed as two independent packages:

1. **Native CLI & TUI (`daemonitor-cli` + `daemonitor-cored`)** — standalone Go binaries with no JDK or desktop runtime required.
2. **Desktop application (`Daemonitor`)** — Compose Multiplatform desktop app with a bundled JDK 21 runtime and bundled `daemonitor-cored`.

Both interfaces connect to the same local `daemonitor-cored` process and share `<appSupportDir>/watcher.db`.

## Native CLI & TUI

### Homebrew (macOS and Linux)

```bash
brew tap cdsap/tap
brew trust cdsap/tap  # Homebrew 7+
brew install daemonitor-cli
```

The Homebrew formula installs both `daemonitor-cli` and `daemonitor-cored` for macOS (`arm64`, `x64`) and Linux (`x64`).

To update:

```bash
brew update && brew upgrade daemonitor-cli
```

To uninstall:

```bash
brew uninstall daemonitor-cli
```

### GitHub Releases (macOS, Linux, Windows)

Download the prebuilt archive for your platform from [GitHub Releases](https://github.com/cdsap/daemonitor/releases/latest):

| Platform | Architecture | Archive pattern |
|---|---|---|
| macOS | Apple Silicon (`arm64`) | `daemonitor-cli-<version>-macos-arm64.zip` |
| macOS | Intel (`x64`) | `daemonitor-cli-<version>-macos-x64.zip` |
| Linux | `x64` | `daemonitor-cli-<version>-linux-x64.zip` |
| Linux | `arm64` | `daemonitor-cli-<version>-linux-arm64.zip` |
| Windows | `x64` | `daemonitor-cli-<version>-windows-x64.zip` |

Extract the archive and place both `daemonitor-cli` and `daemonitor-cored` on your `PATH` (or keep them in the same directory so `daemonitor-cli` can auto-start `daemonitor-cored`).

Verify installation:

```bash
daemonitor-cli --version
```

## Desktop application

Download the installer for your operating system from [GitHub Releases](https://github.com/cdsap/daemonitor/releases/latest):

| Platform | Architecture | Installer | Update package |
|---|---|---|---|
| macOS | Apple Silicon (`arm64`) | `.dmg` | `.zip` |
| Linux | `x64` | `.deb` | `.tar.gz` |
| Windows | `x64` | `.msi` | `.zip` |

Checksum files (`checksums.txt` and per-artifact `.sha256` sidecars) are published alongside every release.

### Updating the Desktop application

The Desktop app checks GitHub Releases on startup and exposes manual update controls in **Settings → Application updates**.

- Direct installs (`.dmg`, `.msi`, `.deb`) can check, download, and apply updates from **Settings**.
- Builds packaged with `-Pdaemonitor.distribution=APP_STORE` defer updates to the App Store (`ManagedByAppStore`).

### Uninstalling the Desktop application

- **macOS**: Move `Daemonitor.app` to Trash. Optional local data lives in `~/Library/Application Support/Daemonitor`.
- **Linux (`.deb`)**: `sudo apt remove daemonitor`. Optional local data lives in `~/.local/share/Daemonitor` (or `$XDG_DATA_HOME/Daemonitor`).
- **Windows (`.msi`)**: Uninstall from **Settings → Apps**. Optional local data lives in `%LOCALAPPDATA%\Daemonitor`.

## Runtime vs. JVM telemetry requirements

Daemonitor separates its **own runtime requirements** from the **optional diagnostic tools** needed to collect live JVM telemetry from monitored processes:

| Capability | Requirement |
|---|---|
| Running `daemonitor-cli` and `daemonitor-cored` | None — standalone native binaries |
| Running the Desktop app | None — bundles JDK 21 and `daemonitor-cored` |
| OS metrics (RSS, CPU, threads, I/O, physical footprint) | OS permissions to inspect target processes (typically same user) |
| Live JVM heap, GC, JIT, code cache, safepoints, class loading | JDK diagnostic tools (`jcmd`, `jstat`, `jinfo`) reachable via the target process's JDK, `JAVA_HOME/bin`, or `PATH`, and same-user attach permissions |

!!! note "Successful installation does not guarantee every JVM metric"
    If a monitored JVM runs under a JRE without `jcmd`/`jstat`, uses a different user account, or restricts attach permissions, Daemonitor still collects OS metrics and marks unavailable JVM fields as `null` rather than zero. See [Unavailable JVM metrics](../troubleshooting/unavailable-jvm-metrics.md).
