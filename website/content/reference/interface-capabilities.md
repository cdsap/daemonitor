# Interface capabilities reference

This matrix compares what is directly exposed by each Daemonitor user-facing interface based on the current implementation. A capability is marked **Supported** only when that interface exposes it directly.

| Capability | Desktop | TUI | CLI (`daemonitor-cli`) | MCP |
|---|---|---|---|---|
| **Live process monitoring** | Supported | Supported | Supported (`ps`, `ps --watch`) | Supported (`daemonitor_current_processes`) |
| **Process discovery & classification** | Supported | Supported | Supported | Supported (via snapshot/history) |
| **Operating system measurements** | Supported | Supported | Supported | Partial (process fields in JSON) |
| **JVM telemetry** | Supported | Supported | Supported | Partial (process fields in JSON) |
| **Process hierarchy & aggregation** | Supported (Flat / Grouped toggle) | Supported (`v`, expand/collapse `h`/`l`/`E`/`C`) | Not supported (flat rows) | Not supported |
| **Adaptive JVM / native columns** | Supported (section policies) | Supported (per-section layouts) | Supported (`ps` adapts plain headers) | Not applicable |
| **Interactive column sorting** | Not supported | Supported (`s` / `S`) | Not supported | Not supported |
| **Process details / inspector** | Supported (split panel) | Supported (`Enter`, 1–3 panes) | Supported (`ps --details`) | Partial (process fields in JSON) |
| **Gradle daemon log tailing** | Supported (Inspector bottom panel) | Supported (`GRADLE LOG` pane) | Supported (`logs [pid]`) | Not supported |
| **Resource timelines** | Supported (`Visual` tab) | Supported (sparklines in Details) | Not supported | Not supported |
| **Historical process measurements** | Supported (Visual & History views) | Supported (recent trends in Details) | Supported (`history`, `metrics`, `events`) | Supported (via `daemonitor_builds_for_process`) |
| **Structured data exports (`json`/`jsonl`/`csv`)** | Not supported | Not supported | Supported (`--format`, `export`) | JSON-RPC responses only |
| **Host & capability diagnostics** | Not supported | Supported (in Details) | Supported (`host`, `health`, `metrics list`) | Not supported |
| **Process termination** | Not supported (read-only) | Supported (`x` / `X` with safeguards) | Not supported | Not supported (read-only) |
| **CI RSS threshold gate (`--fail-on-rss`)** | Not supported | Not supported | Supported (`ps --watch --fail-on-rss`) | Not supported |
| **Build History (advanced)** | Supported (`History` tab) | Supported (Recent builds in Details) | Supported (`builds`) | Supported (`daemonitor_search_history`, `daemonitor_builds_for_process`) |
| **Observation sessions (advanced)** | Views saved sessions in History | Not supported | Supported (`observe`, `sessions`) | Not supported |
