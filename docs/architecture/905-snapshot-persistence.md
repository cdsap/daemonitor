# One writer for Live and History

Phase 2 design for [#905](https://github.com/cdsap/daemonitor/issues/905) under #902. Apply the [metric contract](903-metric-contract.md) and [capability checks](904-capability-providers.md). No schema or runtime changes in this phase.

## Decision and evidence

The host's snapshot owner selects authorized observations once, before either persistence or publication. Live and History agree on every retained metric for a given snapshot. Different hosts, observation times and storage scopes can legitimately differ.

At e247276, cored/internal/monitoring/coordinator.go:35–47 collects and attempts persistence. monitoring/ingestion.go:22–102 consumes that result and publishes the latest snapshot. The desktop then enriches Store rows in StoreHeap.kt:159–199. PollMonitoring.kt:56–61 skips sample saves in HostGradleLogs. Consequently a displayed heap value can be absent from the Store database. Enabling desktop saves would create a second writer.

## Ownership by mode

Choose once at composition time. GoCoreWiring.kt:23–48 checks database ownership and identity. MonitoringMode.kt:60–94,115,161,189 selects Kotlin responsibilities. Require positive ownership evidence before any durable write. An unknown or changed binding must fail closed for writes, even if log access is authorized.

| Mode | Process sample writer | Builds and readers |
| --- | --- | --- |
| SharedCoreOwnedPersistence | Bound Go core | Core writes builds. Desktop reads retained data. CLI reads that core. |
| HostGradleLogs | Signed Store core in its own storage scope | Desktop aggregates granted Gradle logs only. Core retains ownership of other ingestion. Assign each build source once. |
| Local including JVM fallback | Kotlin PollMonitoring through local sample repository | Desktop aggregates local logs. Require sole writer ownership before opening the same database. A CLI connected to another core has a separate scope. |
| RemoteBuilds when explicitly configured | Kotlin writes its own local process samples | Import completed builds into that local scope. Never import a remote process stream implicitly. |
| HttpReadOnly or SSH browsing | Source host's existing writer only | Read remote snapshots and retained history through the pinned session. No local mirror. Unavailable endpoints stay unavailable. |
| Optional companion | No additional writer in the receiving scope | Supply observations only. A temporary Direct database is never Store History. |

## Proposed flow

1. Discovery establishes the active incarnation set. Bind provider input to authenticated host, producer epoch, grant generation and allowed families. For host-granted files, the desktop reads under its scoped grant and supplies only authorized numeric observations to the bundled owner over a private, authenticated local interface. Keep SSH and public read-only endpoints unable to submit samples.
2. Start validation with a 1 MiB frame limit, 1,024 rows and 256 pools per row. Reject malformed or oversized frames as a whole. Keep only the latest eligible candidate per active incarnation, provider and family in a bounded mailbox. Reject excess entries and count drops without logging raw data. Expire on exit, revocation or stream loss. Never wait for a provider on the polling thread.
3. At the poll cutoff recheck lease and active process identity. Deduplicate provider updates by epoch, host, PID, start, family, provider and measurement time. Drop reordered or conflicting replays. Apply #903 source age and receiver monotonic expiry, quality and tie rules per family. Preserve valid GC when heap fails. Carry an unexpired observation into later OS ticks with its original timestamp. It is one measurement across multiple snapshots.
4. Freeze the snapshot with source time and increasing owner sequence. Submit it to the sole writer and publish the same metric fields to Live and CLI. Consumers can format units, indicate expiry or remove revoked data. They cannot resample or substitute another value. History reads committed observations as acquired. A late input can participate only in a later tick.
5. On a write failure keep valid Live data and report persistence unavailable with the last confirmed commit. Never advance durable readiness or fabricate a History row. Retry only the identical pending transaction within a bounded budget. Resolve uncertain commits by lookup. Once superseded, expose a gap instead of inserting out of order. Keep build and lifecycle failure reporting separate from sample commit status.

## Proposed durable identity and compatibility

Today store/store.go:162–257 indexes incarnation and timestamp without making them unique. InsertSnapshotForHost at lines 679–790 uses a transaction. Two distinct ticks can share a wall-clock timestamp.

Use a unique receipt keyed by storage scope, host_id, core_instance_id and sequence, committed atomically with the sample batch. Accept one row per known incarnation in that batch. A duplicate receipt skips all inserts. A new producer epoch starts a new sequence. Reject retired epochs before storage. Unknown identities stay source-local and cannot participate in cross-source joins. Keep time-based queries and legacy projections intact.

Prototype additive receipt and metadata tables linked by process_samples.id, with per-field state, source, quality and family timestamps. Preserve existing nulls and units. Older rows without metadata remain unknown where validity cannot be established. Explicitly flag fields without durable representations, such as detailed pools in the current sample insert, until a versioned projection exists. Do not reconstruct them from current Live values. Prune metadata with samples and keep the active epoch high-water mark against replay. Test upgrade, old reader compatibility, retention and rollback on disposable database copies before enabling writes. Roll back by disabling new ingestion and returning to the previous sole writer after shutdown.

## Worked acceptance trace

One Store scope, host A, PID 42, start 100, epoch E1. Times in source milliseconds. The authorized heap reader has a 30,000 ms budget. CLI expectations apply only to an authorized reader of this same snapshot. Build 9's standalone Direct CLI does not read Store storage.

| Event | Live and same-source CLI | History |
| --- | --- | --- |
| Tick 1 at 1,000, heap pending | RSS 512 MiB, heap unknown | One tick with no measured heap |
| Heap 80 MiB measured at 950 arrives after cutoff. Tick 2 at 2,000 | Heap 80, measurement time 950 | Tick 2 contains 80. Tick 1 unchanged |
| Same provider frame repeats and tick 2 commit is retried | No age reset | Still two rows |
| Tick 3 at 3,000, heap 90, SQLite write fails | 90 with persistence warning | Last commit remains tick 2 |
| Tick 4 at 4,000, grant revoked, delayed heap 95 arrives | OS remains visible, heap permission_denied | Tick 4 records no heap. Tick 3 remains a gap |
| Reconnect to E2 with permission restored | Clear old cache. Reject E1 frames. Require a new measurement | Existing rows preserved, no replay |
| E2 tick 1 at 6,000, PID 42 now starts at 5,500 | Reject start 100. Accept measured zero for the new process | New incarnation, no delta against the old process |

## Open decisions for validation

- Can the signed host supply scoped observations over a private channel without exposing a general write endpoint? If unavailable, keep that provider disabled.
- Which Kotlin and Go schema versions tolerate additive metadata, and how should an operator distinguish persistence gaps from ordinary sampling gaps?
- What memory, latency and storage limits hold under large Bazel builds? Measure queue drops and confirm bounded retry behavior before fixing defaults.
