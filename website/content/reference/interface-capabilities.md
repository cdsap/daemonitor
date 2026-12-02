# Interface capabilities reference

This matrix compares what is directly exposed by each Daemonitor user-facing interface based on the current implementation. A capability is marked **Supported** only when that interface exposes it directly.

| Capability | Desktop | TUI | CLI (`daemonitor-cli`) | MCP |
|---|---|---|---|---|
| Live process listing | Supported | Supported | Supported (`ps`, `ps --watch`) | Supported (`daemonitor_current_processes`) |
| Process details / inspector | Supported (split panel) | Supported (`Enter`, 1–3 panes) | Supported (`ps --details`) | Partial (process fields in JSON) |
| Gradle, Xcode, & Kotlin Toolchain classification | Supported | Supported | Supported | Supported (via snapshot/history) |
| Grouped parent hierarchy | Supported (Flat / Grouped toggle) | Supported (`v`, expand/collapse `h`/`l`/`E`/`C`) | Not supported (flat rows) | Not supported |
| Interactive column sorting | Not supported | Supported (`s` / `S`) | Not supported | Not supported |
| Adaptive JVM / native columns | Partial (Inspector adapts; Live table fixed) | Supported (3 adaptive layout families) | Supported (`ps` adapts plain headers) | Not applicable |
| Visual resource timelines | Supported (`Visual` tab) | Supported (sparklines in Details) | Not supported | Not supported |
| Correlated build history | Supported (`History` tab) | Supported (Recent builds in Details) | Supported (`builds`) | Supported (`daemonitor_search_history`, `daemonitor_builds_for_process`) |
| Gradle daemon log tailing | Supported (Inspector bottom panel) | Supported (`GRADLE LOG` pane) | Supported (`logs [pid]`) | Not supported |
| Process termination | Not supported (read-only) | Supported (`x` / `X` with safeguards) | Not supported | Not supported (read-only) |
| Explicit observation sessions | Not supported (views saved Xcode builds in History) | Not supported | Supported (`observe`, `sessions`) | Not supported |
| Structured exports (`json`/`jsonl`/`csv`) | Not supported | Not supported | Supported (`--format`, `export`) | JSON-RPC responses only |
| Host & capability diagnostics | Not supported | Supported (in Details) | Supported (`host`, `health`, `metrics list`) | Not supported |
| CI RSS failure gate (`--fail-on-rss`) | Not supported | Not supported | Supported (`ps --watch --fail-on-rss`) | Not supported |
