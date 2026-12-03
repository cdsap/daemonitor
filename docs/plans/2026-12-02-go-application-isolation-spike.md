---
title: Go application isolation spike
created: 2026-12-02
status: planned
tracking_issue: 707
---

# Go application isolation spike

## Goal and scope

Make the monitoring lifecycle reusable without HTTP while preserving existing behavior. This is an incremental extraction inside the current module, not a new service deployment or public SDK. The baseline is main at `58b0c520765d76a78b723597610c47fa4856c984`.

Tracking issue: https://github.com/cdsap/daemonitor/issues/707.

## Findings verified in source

- `internal/api/server.go` constructs SQLite, process collectors, ecosystem watchers, aggregation and session tracking. It also owns HTTP lifecycle and exposes mutable adapter internals to startup.
- `internal/api/monitoring.go` owns cadence changes, retention, Gradle/Bazel ingestion, enrichment, passive Xcode tracking and persistence readiness. Extracting only `monitoring.Coordinator` has not isolated the complete application.
- `internal/logs/watcher.go`, `internal/logs/bazel.go` and `internal/bep/rich.go` import `poll` for redaction. Consequently `builds -> logs -> poll -> heap` is a package dependency path even though build aggregation does not run probes.
- `internal/model/process.go` imports telemetry values from `platform`, a package which also compiles native OS adapters. `client` therefore reaches implementation packages transitively.
- `internal/command/command.go` obtains its version from `api.Version`; `cmd/daemonitor-cored/main.go` sets nested collector/prober fields on the HTTP server.
- `scripts/check-domain-boundaries.py` checks Kotlin domain imports. It does not enforce Go architecture rules.

Useful existing seams are `monitoring.SnapshotSource`/`SnapshotWriter`, `sessions.DetailedSampleSource`/`BuildSessionPersistence`, `platform.PlatformCollector`, value-based session summary calculations and rendering-neutral analysis. Retain and extend these rather than introducing parallel abstractions.

## Proposed dependency direction

```mermaid
flowchart TD
    entry[CLI / daemon entrypoints] --> wiring[Composition and explicit config]
    wiring --> http[HTTP adapter]
    wiring --> app[Monitoring application]
    wiring --> adapters[SQLite / process / file adapters]
    http --> app
    app --> contracts[Application-owned ports and shared values]
    adapters --> contracts
    app --> policy[Redaction / classification / summaries]
    policy --> values[Telemetry and domain values]
```

The application must not construct or import the concrete SQLite store, OS collector or HTTP adapter. Small consumer-owned interfaces describe actual needs; no universal repository or generic ingestion framework is required. Concrete watcher adapters may translate file/process evidence into application values. Preserve existing streaming parsers and aggregation algorithms.

## Implementation units and PR stack

| Unit | Issue | Change | Parent |
|---|---|---|---|
| U1 | [#708](https://github.com/cdsap/daemonitor/issues/708) | Extract redaction and pure classification policies | Spike/base |
| U2 | [#709](https://github.com/cdsap/daemonitor/issues/709) | Separate telemetry contracts from native adapters | U1 |
| U3 | [#710](https://github.com/cdsap/daemonitor/issues/710) | Explicit runtime config, neutral version/default paths and composition | U2 |
| U4 | [#711](https://github.com/cdsap/daemonitor/issues/711) | Transport-independent monitoring service and lifecycle proof | U3 |
| U5 | [#712](https://github.com/cdsap/daemonitor/issues/712) | Wire HTTP to application ports and remove old orchestration | U4 |
| U6 | [#713](https://github.com/cdsap/daemonitor/issues/713) | Enforce Go import boundaries and document supported reuse | U5 |

U4 may introduce a tested service before U5 wires it, but duplicated active orchestration must be eliminated by U5. No layer may depend on a later layer. Every layer must compile and pass its relevant tests independently against its immediate parent. The issues contain layer-specific acceptance criteria.

Use managed stacked PRs: bottom targets main; each higher PR targets its predecessor. Review and merge bottom-up, update/retarget the surviving stack through the stack tool, then rerun checks against the resulting parents. Closing references belong to the PR which actually completes the issue; planning PRs use non-closing references. No automatic merge.

## Verification contract

Characterize existing behavior before moving it. Move existing implementations and fixtures, preserve expectations, and avoid compatibility wrappers that keep the old dependency direction.

- Policy extraction: existing command-line/log redaction, classification and Bazel/Xcode ownership fixtures; verify `logs`, `bep` and `builds` no longer reach `poll` or `heap`.
- Telemetry extraction: unchanged JSON names, units, unavailable/null values, freshness and capabilities across native adapters. Keep database schema and Kotlin shared-store compatibility intact.
- Composition: default paths, explicit probe cadence/time budget, configured version and release linker injection; CLI autostart and startup failure cleanup.
- Application lifecycle: fake source, clock/trigger and writers; no HTTP listener, SQLite database or real process enumeration. Exercise collection failure, persistence failure while retaining live data, cancellation/join and retention scheduling.
- Ingestion/session integration: Gradle completion and daemon disappearance, BEP/profile enrichment, Xcode passive open/close, first disappearance timestamp and retry of derived history writes. Preserve overlapping-session association and retryable durable acknowledgements.
- HTTP adapter: existing status/JSON/request-limit contracts, readiness and shutdown ordering, plus fake application/readers in adapter tests.
- Final checks: full Go tests, formatting, vet, pinned Staticcheck, relevant stateful-package race tests and CLI/core builds for Darwin/Linux/Windows on amd64/arm64. Run packaged CLI and shared-database smoke when composition/distribution wiring changes. Cross-compilation is not native execution evidence.
- Boundary check: inspect all supported build-tag variants, report dependency paths, and test both a forbidden edge and an allowed edge. Begin enforcing a boundary only once the responsible layer removes existing violations; do not silently grandfather new violations.

## Risks and decisions

The shared SQLite schema is a compatibility boundary with Kotlin, not a reason to move SQL into the domain. Preserve its current ownership and migration protocol. A transport-independent application does not imply a pluggable database product feature.

State ownership matters more than moving files: the service owns scan/session state and worker shutdown; the HTTP adapter reads snapshots through a concurrency-safe port. Explicitly retain separate collection, liveness and persistence readiness semantics. Preserve the current successful-write acknowledgment and retry order.

Extract neutral version/default-path ownership together with every build/linker reference, or packaged binaries can report the wrong version. Preserve socket/named-pipe permissions and bounded probe behavior.

Keep DTOs shared while their contracts agree; JSON tags alone do not justify duplicate domain models. Split values from implementation packages where the import graph shows actual coupling. External Go import reuse remains intentionally unsupported under `internal`; a future public client requires a concrete consumer and its own versioned contract.

## Evidence limits and definition of done

This document records source-grounded design and issue decomposition. It does not claim the proposed service or dependency rules already exist, or that future-layer tests have passed. Runtime evidence must be recorded by each implementation PR.

The program is done when the production monitoring workflow runs without an HTTP server through injected ports, HTTP delegates to it, the dependency paths described above are removed, and automated Go boundary checks prevent regression. All existing supported clients, persistence modes and platform behavior continue to satisfy their contracts.
