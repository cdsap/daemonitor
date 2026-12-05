# Monitoring and persistence boundaries

Daemonitor supports a native Go core, a Kotlin desktop/JVM fallback, and an independently published Gradle plugin. Changes to their boundaries must preserve the supported local, remote-build, and shared-core persistence modes.

## Collection and durability

`cored/internal/monitoring.Coordinator` collects process snapshots through a source port and writes snapshots/lifecycle observations through a writer port. Collection errors and persistence errors have separate outcomes. A failed database write must not turn valid live data into an empty snapshot, or be represented as a successful durable write.

`monitoring.Service` owns polling, host refresh, retention, Gradle/Bazel ingestion, build enrichment and passive Xcode tracking through consumer-sized ports. It borrows its dependencies; `Run` is single-use and returns only after its in-flight polling work finishes on cancellation. The composition root closes collectors and storage after joining `Run` and any direct `Refresh`/`RefreshHost` calls. Tests can inject tickers and time, and `Current` returns a detached, concurrency-safe snapshot and readiness view.

The HTTP adapter owns request decoding and error mapping. `api/monitoring.go` currently composes the service and delegates ingestion; it contains no independent ingestion policy. Moving construction to the core composition root remains the next wiring layer. `/v1/health` retains its IPC liveness meaning and exposes separate process and persistence readiness.

## Composition and supported reuse

`cmd/daemonitor-cored/main.go` is the executable entry point. Runtime
composition supplies the process collector, SQLite store, session registries and
ecosystem ingestion adapters. The HTTP adapter delegates polling and ingestion
to `monitoring.Service`, whose snapshot path uses `monitoring.Coordinator.Poll`
for collection and lifecycle persistence through `SnapshotSource` and
`SnapshotWriter` ports. These paths can run without starting HTTP or IPC.
`internal/monitoring/lifecycle_test.go` exercises the coordinator with controlled
snapshots and the real SQLite writer, including disappearance, durable reopen
and PID reuse. The service tests separately exercise scheduling and cancellation.
Collection fakes supply input; they do not implement lifecycle policy.

External consumers reuse the running core through the existing v1 JSON API over
local IPC (Unix sockets or Windows named pipes). Go CLI and Kotlin clients use
that contract. Go `internal` packages support composition inside this module;
they are not a supported public SDK. Add no public package or SDK until a concrete
consumer requires one.

The dependency direction is adapters → application/policies → values. `model`
and `telemetry` contain shared values; `classification`, `commandline`,
`redaction`, `sessions`, `builds` and `logs` contain selected policies/data;
`observe` tracks collector overhead; `monitoring` coordinates through ports.
These packages must have no production import path to HTTP, SQL/SQLite, IPC,
process collection/probing or native adapters. `telemetry` owns metric values,
availability states and metric constructors. Native `platform` adapters consume
those types directly; compatibility aliases are not retained. Producers and
domain consumers share identical types and JSON fields without making domain
values depend on native collection.

The `bep` package still performs native process discovery and permission checks;
`api/monitoring.go` still composes ecosystem ingestion. They are adapters, outside
the protected policy set. The existing classification dependency test separately
keeps `bep` and the selected policies independent of `poll` and `heap`.

## Session consistency

An acknowledged open or close must have completed persistence. Failed persistence and sample reads return errors and leave the session retryable. Passive close retries preserve the first observed disappearance timestamp and retry derived build-history writes before releasing tracking.

The durable registry retains active sessions only. Closed summaries and duplicate-ID decisions come from the store. Association policy reads overlapping persisted session metadata, so releasing a closed session from memory must not make a concurrent sibling's summary claim unambiguous ownership. In-memory-only registries retain a bounded cache of the latest 128 closed sessions; their idempotency window is that cache, since they have no durable history.

Summary calculations live separately from the registry and receive samples and neighboring session metadata as values. They do not read SQLite or HTTP themselves.

## Retention

Go and Kotlin delete expired process/build data and session rows in a transaction. For both session API families, a closed session expires by its completion timestamp. Delete child/link rows before the parent. An open session, or one that finished within the retention window, survives session cleanup even if it started earlier.

Raw samples still follow the configured retention window. An open session does not suspend raw-sample retention indefinitely; closing an unusually long session summarizes the samples that remain available. Session summaries and raw process/build history consequently have distinct retention clocks.

## Shared SQLite ownership

| Data | Go core | Kotlin |
|---|---|---|
| Process samples/lifecycles | Writer in shared-core mode | Reader in shared-core mode; writer in local/remote-build modes |
| Reconstructed builds | Writer in shared-core mode | Reader in shared-core mode; local aggregator/importer otherwise |
| Named observation sessions | Opens/closes via observation-session API | Reads retained mixed history |
| Anchored build sessions and links | Owns schema and writes | Preserves schema; participates in retention if tables are present |
| Additive schema changes | Maintains Go compatibility migrations | Maintains Kotlin compatibility migrations |

Kotlin's `SharedSchemaMigrations` reuses SQLDelight's canonical definitions to create missing tables in a partial database. It inspects columns before additive changes, upgrades legacy lifecycle tables, and rejects unexpected SQL errors or incompatible base tables. It never replaces an existing table merely because a new canonical CREATE statement exists. Opening a database must release its JDBC connection if initialization fails.

This is an explicit compatibility boundary, not a single unified migration/version system. Keep fixtures for Kotlin-created, Go-shaped, partial and legacy databases. Run the shared-database packaging smoke when distribution wiring changes. A future migration owner or version protocol requires a coordinated change to both runtimes.

## Kotlin domain and readers

Domain values and policies do not import JSON, SQLite, OS collectors, presentation, or application packages. Telemetry JSON mapping belongs to `infrastructure.telemetry`; file privacy and bounded backup-tool execution belong to `infrastructure.files`.

Query consumers use the read-only `BuildQuery` port. Composition roots explicitly provide mixed-history and Bazel detail readers. `BuildOnlyHistory` is a named reduced-history adapter; capability selection must not depend on casting an arbitrary build reader to unrelated interfaces.

## Current launchers and historical migration plans

Native `daemonitor-cli` (CLI/TUI) and Desktop are the supported launchers. Desktop
defaults to Go and retains its explicit `--jvm-collector` fallback. The JVM CLI
module and Desktop headless launcher were retired by #729/#730. Kotlin IPC
adapters now live in `:core-ipc`; root Desktop and `:core` remain separate modules.
References to JVM CLI/headless wiring in the
[Go isolation spike](../plans/2026-12-02-go-application-isolation-spike.md) and
[Kotlin isolation spike](../plans/2026-12-03-kotlin-application-isolation-spike.md)
describe historical migration context, not supported entrypoints.

See the [1.4.1 evidence ledger](../release/1.4.1-evidence.md) for release-specific
verification gaps. Architecture descriptions and existing fixtures do not prove
package readiness or an actual 1.4.0 database upgrade.

## Quality checks and remaining work

CI checks Go formatting, vet, pinned Staticcheck, stateful-package races, and Kotlin domain imports alongside the existing test/package matrix. The source-quality job also runs
`cd cored && go test ./internal/architecture -count=1`. That check follows all
production import paths for Darwin, Linux and Windows on amd64 and arm64 with
CGO disabled, matching release builds. It reports the path to a forbidden import.
Its regression tests use temporary Go modules with actual allowed, forbidden and
platform-selected imports. Test imports are excluded from the production graph
so integration tests can compose real adapters. The Kotlin check remains
`python3 scripts/check-domain-boundaries.py`. Windows-only ACL code stays in the Windows adapter rather than being removed as unused on Unix.

The shared Go/Kotlin behavior fixtures live under `core/src/test/resources/compatibility`
and are consumed by both languages. Desktop retains `--jvm-collector`; the JVM CLI
and headless entrypoints were retired by #729/#730 and must remain absent.
Remaining structural work includes extraction of ecosystem ingestion policies,
lighter Kotlin dependency boundaries, and a Kotlin formatter/static-analysis
baseline. Those are separate from the release correctness patch. These boundaries
do not require separate services, event sourcing, or a domain aggregate for every
metrics DTO. See [the 1.4.1 verification record](../verification/1.4.1-architecture-upgrade.md).
