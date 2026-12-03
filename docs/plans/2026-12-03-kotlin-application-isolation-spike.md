---
title: Kotlin application isolation and reuse spike
created: 2026-12-03
status: planned
tracking_issue: 720
---

# Kotlin application isolation and reuse spike

## Outcome and evidence limits

Make Kotlin monitoring policies reusable across Desktop, JVM headless, CLI and MCP without importing another entrypoint, a UI toolkit, OSHI or SQLite into the application layer. Keep Kotlin/JVM and the current supported collection/persistence modes.

Tracking issue: [#720](https://github.com/cdsap/daemonitor/issues/720). Source baseline: main at `43a6d275f39b418984278eb3b1b3cbb052cb53e8`. This spike is source-grounded planning, not an implemented module extraction or a claim that proposed lifecycle behavior has passed runtime tests. It is independent of the open Go PR heads #716, #717 and #719.

## Existing boundaries worth retaining

`application/PollMonitoring.kt` already collects through `ProcessSource`/`DaemonLogSource`, writes through small ports and delegates build behavior to `BuildProcessingMode`. `MonitoringMode` binds local aggregation, remote-build import and shared-core persistence ownership into explicit configurations. Preserve those distinctions, including the shared-core prohibition on Kotlin sample/build writes.

`domain/BuildCorrelator.kt`, `BuildSampleProvider`, immutable domain values, the redactor and attribution policies are useful reuse seams. `HistoryService`, `SettingsService`, `DefaultDaemonitorQueryService`, `BuildQuery`, `ProcessSampleQuery` and explicit mixed-history/Bazel-detail readers already exist. Domain JSON mapping and file privacy were previously extracted into infrastructure. Extend these boundaries rather than create a parallel service layer.

`MonitoringService` already supplies dispatcher injection, cancellation propagation and stop/join behavior. `WatcherService` already protects asynchronous selection results with generation checks. The update service and MCP controller already isolate significant responsibilities. New work must preserve these protections.

## Findings and their consequences

| Priority | Source evidence | Consequence | Unit |
|---|---|---|---|
| High | `core/build.gradle.kts` uses `api` for OSHI and includes SQLDelight/JDBC alongside domain/application sources | A consumer cannot select the reusable application slice without infrastructure on its dependency path | K1 |
| High | Root `build.gradle.kts` depends on `:cli`; GoCoreClient, snapshot parsing, bootstrap and wiring live in `cli/.../coreipc` | Desktop reuses adapters through a presentation executable module | K2 |
| High | `CliMain.kt` and `HeadlessMain.kt` own polling/retry/delay loops despite an existing `MonitoringService` | Scheduling, failure and cancellation policy can diverge across launchers | K3 |
| High | `MonitoringService.start` cancels a prior job before starting another without joining it; `CoreContainer` owns collector/database close | Restart concurrency and shutdown/resource ordering need an explicit, tested owner | K3/K4 |
| Medium | `AppContainer` exports concrete database/settings implementations and casts `ProcessSource` to `HostContextSource`; `DaemonitorMcpStdio.run` defaults to concrete adapters | Composition leaks concrete resources and implicit capability selection to consumers | K2/K4 |
| Medium | `WatcherService` constructs ViewModels and coordinates monitoring, history, MCP, settings, host/tail/build selection and retained timelines | One facade has several reasons to change; responsibilities can be separated using existing services | K4 |
| Medium | `WatcherDatabase` implements build/sample writers, history/query readers, retention and correlation samples | Shared connection/transaction ownership is useful, but mapping/read/write implementation responsibilities can be delegated | K5 |
| Medium | `scripts/check-domain-boundaries.py` checks only project import statements within domain; no formatter/static-analysis configuration was found | Fully qualified/external references, classpath leakage and coroutine misuse lack equivalent automated gates | K6 |

These are architecture findings. Source inspection alone does not prove a runtime leak, observed UI freeze or overlapping poll in production. Characterize those mechanisms before changing behavior. Having many interfaces on a SQLite adapter is not itself a reason to create multiple databases or transaction owners.

## Proposed ownership and dependency direction

```mermaid
flowchart TD
    desktop[Desktop / Compose adapter] --> monitoring[monitoring: domain, ports, policies and lifecycle]
    cli[JVM CLI / headless presentation] --> monitoring
    mcp[MCP adapter] --> monitoring
    desktop --> ipc[core-ipc: transport and JSON adapters]
    cli --> ipc
    ipc --> monitoring
    composition[Explicit composition roots] --> runtime[core: OS and SQLite adapters]
    composition --> ipc
    composition --> monitoring
    runtime --> monitoring
    plugin[Independent Gradle plugin] --> protocol[Its bounded observation protocol]
```

Use the smallest useful module split: introduce `:monitoring` for reusable policies/contracts and `:core-ipc` for shared Go-core adapters. Keep `:core` as JVM infrastructure and composition during the transition. Module names are proposed; the required result is an enforceable dependency direction. Keep the existing domain/application packages where practical to limit churn. Do not turn every package into a Gradle project.

Move application-owned contracts out of implementation ownership as required, including the history/settings/sample values currently under `persistence`. Keep a single canonical type for each concept. Select only justified public APIs; prefer `internal` for module implementation details. A temporary facade or re-export must have named consumers and a removal condition.

The pure monitoring module may use Kotlin/JVM standard types and a small coroutine dependency. It must not depend on OSHI, Compose, SQL drivers/generated queries, IPC implementations, platform collectors or a launcher. A tiny fake-backed consumer must prove this through its resolved classpath, not just package names.

## Incremental issues and stacked PRs

| Unit | Issue | Deliverable | Parent |
|---|---|---|---|
| K1 | [#721](https://github.com/cdsap/daemonitor/issues/721) | Monitoring contracts/policies and a dependency-light module | Foundation PR |
| K2 | [#722](https://github.com/cdsap/daemonitor/issues/722) | Shared IPC adapter module and explicit capability wiring | K1 |
| K3 | [#723](https://github.com/cdsap/daemonitor/issues/723) | One structured lifecycle policy for Kotlin launchers | K2 |
| K4 | [#724](https://github.com/cdsap/daemonitor/issues/724) | Focused desktop coordinators and explicit resource ownership | K3 |
| K5 | [#725](https://github.com/cdsap/daemonitor/issues/725) | Focused SQLite read/write implementations behind existing ports | K4 |
| K6 | [#726](https://github.com/cdsap/daemonitor/issues/726) | Boundary checks, Kotlin quality gates and shared behavior fixtures | K5 |

Publish the foundation against main. Each implementation PR targets its immediate predecessor while that PR is open, or refreshed main after the predecessor merges. Do not independently generate every layer from the old baseline. Each layer must compile and test against its parent and cannot depend on a later layer. Use managed stack tooling, verify remote base/head references, merge bottom-up and revalidate/retarget surviving layers. No automatic merge.

The foundation is a planning PR. The six implementation PRs are planned, not created or completed by this spike. Use non-closing references here; only a PR which satisfies a unit's acceptance criteria closes that issue.

## Lifecycle and error semantics to settle in implementation

Retain the existing monitoring service and define exactly one active polling owner. Specify whether repeated start is rejected or serialized; in either case an old poll must be joined before a replacement mutates the stateful aggregator. Reuse one policy for retry, cadence and stop, with launcher-specific rendering/input/tray behavior as adapters.

Inject dispatchers, clocks and cadence; use virtual time for scheduler tests. Keep `CancellationException` distinct from operational failures in suspend paths. `runCatching` is not forbidden everywhere: entrypoint exit handling and pure parsing have different contracts from suspend retry loops. Blocking JDBC/OS calls need an explicit execution and shutdown strategy; adding `suspend` or virtual-time tests does not prove those operations are interruptible.

Document resource acquisition and ownership. A failed composition closes only resources it acquired; normal teardown stops and joins work before database/collector closure. Borrowed dependencies stay open. Avoid implicit live database/collector construction in reusable APIs and tests.

Characterize collection, persistence, query and presentation errors separately. Preserve prior valid UI state where the current contract does so; do not turn a failed SQL read or an unavailable sample into a successful empty value. Any intentional correction to visible error behavior needs a focused regression and its own explanation in the implementation PR.

## Persistence, IPC and publication constraints

Keep local, remote-build and shared-core modes, canonical SQLDelight definitions, `SharedSchemaMigrations`, additive compatibility handling, retention transactions and session rules from `docs/architecture/monitoring-boundaries.md`. Split responsibilities behind one connection/transaction owner. This work does not authorize a schema migration or a new Go/Kotlin version protocol.

Move IPC transport/parsing/bootstrap ownership together and preserve core database-path matching, freshness/null semantics, deadlines, error mapping and fallback choice. Supply resolved paths/defaults from composition or move neutral configuration to its canonical owner; `GoCoreWiring` currently imports `AppDirectories` from `:core`, so leaving that dependency in place would defeat the extraction. Preserve current platform support; moving a Unix-socket client does not add named-pipe support.

The Gradle plugin is independently published and deliberately avoids application dependencies. Its bounded POST observation client and the application GET client have different status/size/deadline semantics. Keep that distinction until shared primitive extraction demonstrates equivalence and independent artifact/version compatibility. Do not make the plugin transitively depend on Desktop, OSHI, SQLDelight or the entire monitoring application. Its JSON source-directory reuse is a build boundary to revisit only with a publication-safe ownership strategy.

## Verification and acceptance

Reuse existing test homes: `PollMonitoringTest`, `WatcherRuntimeTest`, `MonitoringServiceTest`, query/history/settings tests, `WatcherServiceTest`, `AppContainerTest`, selection/timeline/ViewModel tests, `GoCore*Test`, `CoreOwnsDatabaseTest`, `WatcherDatabaseTest`, `SharedSchemaMigrationTest`, MCP tests and Gradle-plugin TestKit tests. Move implementation and its existing assertions together; do not replace behavioral tests with import checks.

Each issue contains detailed acceptance criteria. The program-level checks are:

- Resolve a minimal monitoring consumer classpath and prove it excludes UI/OS/SQL adapters. Verify Desktop has no `:cli` project dependency and IPC has no presentation dependency.
- Exercise all persistence modes with fakes; retain writer ownership, redaction, process-incarnation identity, unavailable values and measurement timestamps.
- Use virtual-time lifecycle tests for retry, cancellation, stop/join, repeated start and restart; separately exercise bounded blocking adapters and resource cleanup on supported hosts.
- Preserve stale-selection guards across host/tail/build/timeline completion, read-only query capabilities and honest error reporting.
- Run affected module tests per layer and the full Kotlin suite before completion, including UI and plugin functional tests on the supported platform matrix. Verify CLI/desktop distribution, shared Go/Kotlin database and native packaging when wiring changes.
- Extend the existing Kotlin boundary check to external/fully qualified references and Gradle classpaths, with forbidden-edge and allowed-edge tests. An import regex alone is insufficient.
- Select pinned formatting/static-analysis tools compatible with the repository's Kotlin 2.4.20, Gradle 9.6.1 and Java 21 setup. Establish a reviewed baseline; fail new violations. Keep mechanical formatting separate from architecture changes.
- Add shared Go/Kotlin fixtures for classification/redaction/attribution. Explicitly record supported divergences, including Desktop Attach versus native JVM probing. Run both consumers; do not require identical behavior where product contracts intentionally differ.

The existing `python3 scripts/check-domain-boundaries.py` passes on the inspected baseline. No proposed module, coroutine contract, quality task or new fixture corpus has been implemented or tested by this documentation-only change.

## Decisions and non-goals

Improve single responsibility through concrete ownership and consumers. DDD is useful for build correlation, process identity and persistence ownership; it does not require an aggregate for every metric DTO. Prefer small existing abstractions and typed configuration over a generic framework.

This is Kotlin/JVM reuse. Kotlin Multiplatform, iOS, a published monitoring SDK, a UI redesign, dependency upgrades, universal transport replacement and Go production changes are outside this spike. Keep existing toolchain versions unless an implementation issue demonstrates a separately reviewed need.

## External guidance

The approach follows Kotlin's [API simplicity and testability guidance](https://kotlinlang.org/docs/api-guidelines-minimizing-mental-complexity.html): keep a small set of reusable abstractions and make core/optional behavior clear. [Coroutine contexts and dispatchers](https://kotlinlang.org/docs/coroutine-context-and-dispatchers.html) inform explicit execution/parent-job ownership. The independently published plugin must retain source, binary and behavioral compatibility as distinct concerns under Kotlin's [compatibility guidance](https://kotlinlang.org/docs/api-guidelines-backward-compatibility.html).
