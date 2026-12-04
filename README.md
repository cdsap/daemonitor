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

**1.4.1 preparation:** [draft release notes](docs/release/1.4.1-notes.md) ·
[acceptance evidence and known limitations](docs/release/1.4.1-evidence.md).
Release acceptance remains pending the dependency and native-platform evidence.

---

## Install

### Desktop app

Grab the installer for your OS from
[GitHub Releases](https://github.com/cdsap/daemonitor/releases/latest):

| OS | Installer | In-app update package |
|----|-----------|------------------------|
| macOS | `.dmg` | `.zip` app bundle |
| Windows | `.msi` | `.zip` app directory |
| Linux | `.deb` | `.tar.gz` standalone image |

Asset names include the CPU architecture (`x64` or `arm64`), for example
`Daemonitor-1.4.0-macos-arm64.dmg`. No project-local Gradle setup is required.

On Linux, prefer the `.deb` for installs and the `.tar.gz` for writable standalone updates. See
[Linux Update Distribution](docs/linux-update-distribution.md).

### CLI

```bash
brew tap cdsap/tap
brew trust cdsap/tap   # Homebrew 7+
brew install daemonitor-cli
daemonitor-cli
```

The released CLI is a **native Go binary** (Bubble Tea TUI). It does **not** require a JDK.
`daemonitor-cli` auto-starts packaged `daemonitor-cored` when needed and talks to it over the local
socket API. You can also download `daemonitor-cli-*.zip` from
[Releases](https://github.com/cdsap/daemonitor/releases/latest) (contains `daemonitor-cli` +
`daemonitor-cored`).

Useful commands:

```bash
daemonitor-cli              # interactive monitor (TTY)
daemonitor-cli top          # force TUI
daemonitor-cli ps           # one plain snapshot
daemonitor-cli ps --json    # machine-readable snapshot
daemonitor-cli ps --project daemonitor --format csv
daemonitor-cli history --since 1h --limit 500 --format jsonl
daemonitor-cli ps --format plain       # find the active daemon PID
daemonitor-cli builds --pid 12345      # show that daemon's build history
daemonitor-cli ps --watch --poll-interval 5s --until 1m
daemonitor-cli ps --watch --fail-on-rss 8192
daemonitor-cli health
```

Full flag reference: [CLI commands reference](https://cdsap.github.io/daemonitor/reference/cli-commands/).
Specification: [`docs/specs/daemonitor-native-cli-tui-spec.md`](docs/specs/daemonitor-native-cli-tui-spec.md).

### Gradle plugin

The desktop app and CLI show **live** Gradle/Bazel processes. They do not mark which samples
belong to a **specific** Gradle build—so CI and headless runs have no per-build process
summary unless something opens a session around that invocation.

The [Gradle plugin](https://plugins.gradle.org/plugin/io.github.cdsap.daemonitor)
(`io.github.cdsap.daemonitor`) does that: it opens a named observation session on a running
`daemonitor-cored` at build start, closes it at the end, and publishes one window summary
(local `build/daemonitor/observation-summary.json`, optional GBOS / Develocity custom values,
MCP-searchable retention). Apply it when you need build-scoped RSS/heap/GC for that Gradle
run. Skip it if you only use Daemonitor interactively.

```kotlin
// settings.gradle.kts — Settings plugin (apply here, not in build.gradle.kts)
plugins {
    id("io.github.cdsap.daemonitor") version "0.1.3"
}
```


Requires reachable `daemonitor-cored` (or `-Pdaemonitor.cored.socket=…`). Missing cored →
warning only; the build still succeeds. Details:
[gradle-plugin/README.md](gradle-plugin/README.md) ·
[website](https://cdsap.github.io/daemonitor/#gradle-plugin).

---

## What you get

### Live Monitor (desktop)

![Daemonitor Live monitor showing Gradle and Bazel processes, metrics, status badges, process details, MCP status, and the headless toolbar action](docs/images/live-monitor.png)

- Gradle JVMs by type (daemon, wrapper, Kotlin daemon, Gradle worker, other)
- Bazel server, test, and worker processes (classified from argv — never calls `bazel info` / `dump`)
- RSS, live heap (when Attach/JMX works), CPU, and uptime
- Summary tiles, memory-pressure badges, and a tabbed detail panel (Overview / JVM / OS·I/O / Process / Gradle) with log tail
- Use the native CLI/TUI for terminal collection

First-poll CPU shows `…` / `sampling…` until a delta exists; `0%` means idle after that. Live heap
stays `n/a` for wrappers and Gradle workers (daemons / Bazel servers when the HotSpot probe works).
More detail: [JVM heap collection](docs/jvm-heap-collection.md).

### CLI (terminal)

![Daemonitor CLI process table showing Gradle and Bazel processes with RSS, CPU, and uptime](docs/images/cli-monitor.png)

Native full-screen TUI (`top`-style): selection, sorting, pause, resize, grouped process hierarchy
(Gradle daemons and Bazel servers as roots), process details, recent build/log context, and a
compact RSS trend — useful on build machines and over SSH:

```bash
daemonitor-cli
ssh -t build-machine daemonitor-cli
```

Keys: `↑/↓` or `j/k` select · `v` grouped/flat · `h/l` fold/expand · `E/C` expand/collapse all ·
`s`/`S` sort · `space` pause · `r` refresh · `enter` details · `x` kill selected · `X` kill all
listed (confirm with `y`) · `q` quit. Grouped rows aggregate a daemon's descendants while keeping
the individual worker rows visible, so process ownership and total resource use are clear at a glance.
Live heap shows `n/a` until the Go core exposes it; RSS / Xmx / CPU remain available.

### Visual

![Daemonitor Visual tab showing Memory/CPU/I/O metric modes, time-window controls, and per-process RSS with live heap and configured heap (-Xmx) timelines for Gradle and Bazel](docs/images/process-visual.png)

Metric-family modes (Memory, CPU, I/O, GC) with live / 15m / 1h windows. Memory mode charts RSS,
live heap, and configured `-Xmx` when known. Click the legend to hide or focus a series.

### Build history

![Daemonitor build history showing Gradle and Bazel rows with status and source tags, BEP source, agent attribution, metrics, and build details](docs/images/build-history.png)

Gradle builds are reconstructed from daemon logs (duration, peak RSS, status, source, and
coding-agent attribution when detectable). Bazel history is **opportunistic**: if a build already
emits Build Event Protocol (BEP) to a local file or socket Daemonitor can read, those rows appear
in History (desktop tool filter: Gradle / Bazel) and under Bazel server details in the TUI —
Daemonitor never enables BEP itself.

History retention follows **Settings** (default 15 days, range 1–90). Desktop PreferGo and the CLI
start `daemonitor-cored` with that window and restart it if a running core still has a different
one — so upgrades keep the retention you already chose.

The native CLI supports bounded, composable investigation filters, for example
`daemonitor-cli builds --pid 12345 --since 1h --status FAILED --project daemonitor`. Active daemon
history is incarnation-scoped; omitting `--pid` queries retained global history. Summaries include
matching count, failures, average duration, and latest status. Log snippets are opt-in with
`--include-logs`.

### MCP (optional)

A local, read-only MCP server so agent tools can inspect history and current processes — same
SQLite database, same redaction rules. Enable it in **Settings**, then paste the URL and token into
your MCP client. Details and examples:
[website](https://cdsap.github.io/daemonitor/#mcp) and the MCP section below.

---

## Quick start from source

```bash
./gradlew run                      # desktop app
./gradlew stageNativeDaemonitorCli # native Go CLI + daemonitor-cored
build/native-cli-dist/bin/daemonitor-cli
```

Requires **JDK 17+** to run Gradle (the build uses a Java 21 toolchain). Daemonitor needs permission
to read your process list, Gradle daemon logs under `~/.gradle/daemon/<version>/`, and (when
present) local Bazel BEP outputs your builds already write.

---

## Updates

At startup (and from Settings) Daemonitor checks GitHub Releases. When a newer version is available,
Settings shows `(1)`. After you approve a download it verifies the SHA-256 checksum, then stages
**Restart and Update** or opens the platform installer. It never installs silently while running.

---

## Connect MCP

1. Open **Daemonitor → Settings**
2. Enable MCP
3. Copy the local URL and token into your client

HTTP example:

```json
{
  "mcpServers": {
    "daemonitor": {
      "url": "http://127.0.0.1:17333/mcp",
      "headers": {
        "Authorization": "Bearer <token from Daemonitor Settings>"
      }
    }
  }
}
```

The server binds to `127.0.0.1` only. Keep Daemonitor open while connected. It is read-only.

For stdio clients, use the packaged launcher with `--mcp` (not `./gradlew run` — Gradle stdout
corrupts MCP messages):

```json
{
  "mcpServers": {
    "daemonitor": {
      "command": "/Applications/Daemonitor.app/Contents/MacOS/Daemonitor",
      "args": ["--mcp"]
    }
  }
}
```

Tools: `daemonitor_search_history`, `daemonitor_builds_for_process`,
`daemonitor_current_processes`.

---

## How it works

1. **Process polling** ([OSHI](https://github.com/oshi/oshi) / native cored, every 2s) — classify
   Gradle and Bazel process types from argv, then sample RSS, CPU, uptime, and JVM flags
2. **Gradle daemon-log parsing** — build start/end, outcome, working directory, env-var *names* for
   source/agent attribution
3. **Opportunistic Bazel BEP** — when a build already writes BEP locally, ingest retained build rows
   (zero-lock: never invokes `bazel` for observation)

Gradle builds are reconstructed from a daemon's busy→idle window matched to samples in that window.
All retained builds are stored in local SQLite and purged by retention from **Settings** (default
15 days, range 1–90). PreferGo / CLI pass that window to `daemonitor-cored` (exposed as
`retention_ms` on `/v1/health`). Lowering retention deletes older rows and incrementally
compacts the database.

| OS | Data directory |
|----|----------------|
| macOS | `~/Library/Application Support/Daemonitor` |
| Linux | `$XDG_DATA_HOME/Daemonitor` or `~/.local/share/Daemonitor` |
| Windows | `%LOCALAPPDATA%\Daemonitor` |

Contains `watcher.db` and `settings.properties`.

Agent attribution uses env-var names in the daemon log (never values). Known agents: Claude Code,
Cursor, Codex, Gemini CLI, Aider. Ambient variables from Daemonitor's own process are ignored.

---

## Develop

```bash
./gradlew test
./gradlew packageDmg   # macOS
./gradlew packageMsi   # Windows
./gradlew packageDeb   # Linux
```

Tag releases publish installers, per-platform `daemonitor-cli-*-<os>-<arch>.zip`, standalone
`daemonitor-cored-*` binaries, `latest.json`, `update.json`, and checksums, and also publish the
Gradle plugin `io.github.cdsap.daemonitor` (independent version in `gradle-plugin/build.gradle.kts`)
to the [Plugin Portal](https://plugins.gradle.org/plugin/io.github.cdsap.daemonitor). See
[docs/update-metadata.md](docs/update-metadata.md),
[docs/gradle-plugin-release-smoke.md](docs/gradle-plugin-release-smoke.md), and
[gradle-plugin/README.md](gradle-plugin/README.md).

Refresh README / site screenshots after UI changes (synthetic samples only):

```bash
./gradlew captureReadmeScreenshots
# CLI process table (Gradle + Bazel fixture) → docs/images/cli-monitor.png
(cd cored && go run -tags docscreenshot ./cmd/docscreenshot) | python3 scripts/ansi_to_png.py docs/images/cli-monitor.png
cp docs/images/live-monitor.png docs/images/process-visual.png docs/images/build-history.png website/content/assets/screenshots/desktop/
cp docs/images/cli-monitor.png website/content/assets/screenshots/tui/
python3 website/scripts/validate_docs.py
```

`scripts/ansi_to_png.py` needs Pillow (`python3 -m venv .venv-docs && .venv-docs/bin/pip install Pillow`).

**Stack:** Kotlin · Compose for Desktop · OSHI · SQLDelight · Coroutines

**Privacy:** Local-only storage, redacted command lines/logs, owner-only database. Outbound traffic
is limited to GitHub Releases checks and downloads you approve. Telemetry is not uploaded by
default; exports omit full project paths unless `--include-project-path` is explicitly requested.

**Status:** Early (v1.4.0 — Gradle, Bazel, Kotlin Toolchain CLI, and Xcode (iOS / macOS) observation;
`daemonitor-cli observe` build sessions; passive Bazel output-base & rich BEP history). See `requirements.md` for the original spec.
