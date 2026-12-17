# One writer for Live and History

Phase 2 design for [#905](https://github.com/cdsap/daemonitor/issues/905) under #902. Apply the [metric contract](903-metric-contract.md) and [capability checks](904-capability-providers.md). No schema or runtime changes in this phase.

## Decision and evidence

The host's snapshot owner selects authorized observations once, before either persistence or publication. Live and History agree on every retained metric for a given snapshot. Different hosts, observation times and storage scopes can legitimately differ.

At e247276, cored/internal/monitoring/coordinator.go:35–47 collects and attempts persistence. monitoring/ingestion.go:22–102 consumes that result and publishes the latest snapshot. The desktop then enriches Store rows in StoreHeap.kt:159–199. PollMonitoring.kt:56–61 skips sample saves in HostGradleLogs. Consequently a displayed heap value can be absent from the Store database. Enabling desktop saves would create a second writer.

Those StoreHeap references describe the build 9 experiment, not a source file in this checkout. At 9fdb71fa, `Coordinator.Poll` still separates collection errors from persistence errors; `Service.Refresh` publishes the collected snapshot even after a failed write. `PollMonitoring.pollOnce` saves process samples only when `BuildProcessingMode.persistsSamples` permits it. `GoCoreWiring` selects shared-core ownership only after verifying local storage identity, otherwise HTTP-only observation. These are existing boundaries to preserve, not evidence that the ingestion design below is implemented.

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

In Local mode the JVM collector supplies observations; PollMonitoring owns freezing and writing the local snapshot. It does not start or mirror a Go writer. Selecting fallback is explicit, never an automatic response to an identity or storage failure. Switching owners requires stopping and draining the previous runtime before acquiring the database's exclusive sample-writer lease. A second desktop or core must refuse sample writes in that scope while the lease is held. SQLite transaction serialization alone does not establish ownership. A failed ownership check permits observation only, with no sample import.

HostGradleLogs splits **data domains**, not process-sample ownership: the desktop alone reconstructs builds from its granted Gradle logs; the core must not reconstruct those same logs. Other core-owned build sources remain separate. Desktop log-derived project attribution is presentation/build context, not authority to alter retained process metrics. The existing `PollMonitoringTest` checks host-log builds without desktop sample writes. CLI remains a reader of its selected core; there is no JVM CLI endpoint to add for fallback.

## Proposed flow

```mermaid
flowchart TD
    P[Eligible provider under current policy and grant] --> A[Trusted adapter binds host, epoch, incarnation and allowed fields]
    A --> Q[Bounded observation mailbox]
    D[Owner discovers active processes and OS metrics] --> C[Owner validates and selects families at poll cutoff]
    Q --> C
    C --> S[Immutable canonical snapshot: scope, host, owner epoch, sequence]
    S --> W[Sole sample writer attempts atomic commit]
    S --> L[Live and details: same selected metrics]
    S --> CLI[Authorized same-source CLI: legacy projection]
    W --> H[Committed snapshot rows: History and CLI history]
    W --> R[Commit status and last confirmed receipt]
    R --> L
    R --> CLI
```

The owner is the Go monitoring coordinator in core-owned modes and PollMonitoring in Local/RemoteBuilds. Provider adapters perform I/O; the owner selects values; the store implements transactions. Keep SQL, transport and probing outside `cored/internal/monitoring`, as required by [monitoring boundaries](monitoring-boundaries.md). Read-only HTTP/SSH clients consume the source owner's result without a receiving writer.

1. Discovery establishes the active incarnation set. Bind provider input to authenticated host, producer epoch, grant generation and allowed families. For host-granted files, the desktop reads under its scoped grant and supplies only authorized numeric observations to the bundled owner over a private, authenticated local interface. Keep SSH and public read-only endpoints unable to submit samples.
2. Start validation with a 1 MiB frame limit, 1,024 rows and 256 pools per row. Reject malformed or oversized frames as a whole. Keep only the latest eligible candidate per active incarnation, provider and family in a bounded mailbox. Reject excess entries and count drops without logging raw data. Expire on exit, revocation or stream loss. Never wait for a provider on the polling thread.
3. At the poll cutoff recheck lease and active process identity. Deduplicate provider updates by epoch, host, PID, start, family, provider and measurement time. Drop reordered or conflicting replays. Apply #903 source age and receiver monotonic expiry, quality and tie rules per family. Preserve valid GC when heap fails. Carry an unexpired observation into later OS ticks with its original timestamp. It is one measurement across multiple snapshots.
4. Freeze the snapshot with source time and increasing owner sequence. Submit it to the sole writer and publish the same metric fields to Live and CLI. Consumers can format units, indicate expiry or remove revoked data. They cannot resample or substitute another value. History reads committed observations as acquired. A late input can participate only in a later tick.
5. On a write failure keep valid Live data and report persistence unavailable with the last confirmed commit. Never advance durable readiness or fabricate a History row. Retry only the identical pending transaction within a bounded budget. Resolve uncertain commits by lookup. Once superseded, expose a gap instead of inserting out of order. Keep build and lifecycle failure reporting separate from sample commit status.

### Ingestion, ordering and failure rules

These limits are proposed validation defaults, not new runtime configuration in Phase 2.

| Boundary | Required behavior |
| --- | --- |
| Authorization and isolation | Only a private adapter authorized for this scope may submit. Bind host and owner epoch from the verified connection, never from an arbitrary payload or alias. Match positive PID, exact OS start time and compatible runtime against active discovery. Unknown identity may remain an unjoined source row; it cannot enrich another row. Remote observations never enter a local host's mailbox. Recheck grant generation at acceptance and cutoff. |
| Admission bounds | At most 1 MiB encoded bytes, 1,024 rows per frame, 256 pools per row and 128 UTF-8 bytes per pool name. Check byte limits before decoding/allocation. Reject the entire malformed/oversized frame, including invalid numeric fields; reject NaN, infinity and negative measurements. Accept only numeric metric fields and bounded identifiers, never raw logs, paths or commands. |
| Mailbox bounds | Per host, at most four authorized provider sessions, 4,096 incarnation/provider/family entries and 8 MiB of accounted decoded observations, whichever fills first. Replace an entry only with a newer eligible observation; reject a new entry on overflow without evicting an unrelated process. No unbounded secondary queue. Count drops by bounded reason code. These enrichment limits must not truncate OS process discovery or stop OS-only publication. |
| Source ordering | Track monotonically increasing frame sequence per provider session; discard duplicate/older frames before updating the mailbox. A sequence reused with different content is a protocol failure. Within an accepted frame, a family's acquisition time cannot regress. New frame sequence or receipt time cannot make the same measurement new. Cross-provider choice follows #903: fresh eligible values, measured quality, newest within a shared clock, then configured priority for ties; independent clocks use remaining freshness and priority. Preserve the primary on a true tie. |
| Deduplication | Measurement key is scope, host, owner epoch, incarnation, provider, family and acquisition time. Identical repeats are no-ops; conflicting content for the same key is rejected. Remember family high-water marks while active even after a value expires, so eviction cannot resurrect an old measurement. Bound that state with the mailbox; a new session invalidates its predecessors and must supply a fresh baseline. Snapshot receipt deduplication is separate: carrying one heap measurement into two OS ticks legitimately produces two retained rows. |
| Stale rejection | Apply #903 source age plus elapsed receiver monotonic time, with a proposed 30,000 ms JVM budget and 5,000 ms stalled-feed timeout. A disconnected or revoked source is invalid immediately. Reject a measurement later than its source snapshot or earlier than process start. Never compare independent wall clocks directly. A duplicate does not extend the earliest deadline. At exactly the budget the observation is still eligible; beyond it report stale. |
| Partial updates | A frame may omit a family without clearing an unexpired observation. An explicit failed/missing outcome cannot refresh an older value's time; retain it only until its original expiry and retain the failure for diagnostics. Revocation/disconnect clears that source immediately. Select heap used/committed/max as one observation, and GC counts/times as another; do not fill gaps within a family from another provider. Fresh GC can survive absent heap; OS data always remains independent. |
| Cutoff and late results | Freeze one snapshot after draining eligible entries at the cutoff. Providers never block that cutoff. Late input waits for the next tick; it never rewrites an already published or committed snapshot. Deep-copy owned values so providers and consumers cannot mutate that snapshot. Exit, PID reuse, host switch and epoch change clear candidates and delta baselines before the next selection. |
| Persistence bounds | Serialize writes under the owner lease. Keep one in-flight snapshot and at most one pending snapshot, replacing only an unstarted pending snapshot with the latest tick and reporting the omitted tick as a gap. Allow at most two retries of an identical failed transaction within 2,000 ms; stop retrying once superseded. A retry must not recollect, resequence or reselect metrics. Cancel unstarted work on shutdown/ownership loss and drain in-flight work before releasing the lease. |
| Ambiguous commit | Look up the exact receipt before retrying after a timeout or lost acknowledgement. If committed, acknowledge it once. If absent, retry within budget. If lookup fails, status remains unconfirmed, not a confirmed gap; pause new writes until the in-flight outcome is resolved. Live OS collection continues. Never declare failure then silently insert that tick behind a later commit. |
| Failure reporting | Track current snapshot receipt, sample commit state (pending, committed, failed or unconfirmed), last confirmed receipt and bounded failure reason. Expose durability separately from process readiness and lifecycle/build errors. History contains only confirmed commits; a failed tick is an explicit gap in status, never a zero-valued row. Keep raw SQLite/provider errors out of public diagnostics. Legacy CLI stdout, schemas and exit codes stay unchanged; use existing health/diagnostic surfaces until new status metadata is negotiated. |

The stalled-feed timeout invalidates provider candidates, not the host's independent OS collector. Reconnecting even to the same core requires a new provider-session generation; replays from the previous session are rejected. If the core itself restarts, its owner epoch changes as well. Acquisition age remains subject to #903; a handshake does not relabel cached measurements as fresh.

## Proposed durable identity and compatibility

Today store/store.go:162–257 indexes incarnation and timestamp without making them unique. InsertSnapshotForHost at lines 679–790 uses a transaction. Two distinct ticks can share a wall-clock timestamp.

Use a unique receipt keyed by storage scope, host_id, owner epoch and sequence, committed atomically with the sample batch. For a Go owner, the owner epoch is core_instance_id. Accept one row per known incarnation in that batch. A duplicate receipt skips all inserts. A new owner epoch starts a new sequence. Reject retired epochs before storage. Unknown identities stay source-local and cannot participate in cross-source joins. Keep time-based queries and legacy projections intact.

Prototype additive receipt and metadata tables linked by process_samples.id, with per-field state, source, quality and family timestamps. Preserve existing nulls and units. Older rows without metadata remain unknown where validity cannot be established. Explicitly flag fields without durable representations, such as detailed pools in the current sample insert, until a versioned projection exists. Do not reconstruct them from current Live values. Prune metadata with samples and keep the active epoch high-water mark against replay. Test upgrade, old reader compatibility, retention and rollback on disposable database copies before enabling writes. Roll back by disabling new ingestion and returning to the previous sole writer after shutdown.

`storage_id` identifies the storage scope, not proof of locality or a writer lock. Use the verified local binding described in monitoring-boundaries before acquiring ownership. A Kotlin owner needs its own owner epoch and sequence, without claiming to be a Go core. Transactionally persist the receipt, all sample rows and metadata; any insert failure rolls all three back. Lifecycle observations currently use a separate operation and must retain a separate result until explicitly made atomic. Snapshot receipts also exist for empty process lists. Distinct sequences at the same timestamp are distinct ticks; timestamp must not become a uniqueness key.

For existing databases, never assign invented receipt sequences, providers or availability to historical rows. Preserve original IDs, host labels, timestamps, nulls and legacy units. Do not deduplicate old rows heuristically. Legacy start time 0 or empty host cannot establish an enrichment join. New readers project legacy rows as before and mark missing provenance unknown. Old readers must still read the existing columns; while an old writer is running, disable new ingestion and relinquish the new writer lease rather than allowing concurrent ownership. Receipt cleanup must retain a durable active-epoch sequence high-water mark so replay after retention cannot reinsert purged rows. Validate both Go-created and Kotlin-created databases before enabling this design; compatibility is a gate, not an assertion that today's migrations already support it.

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

For that trace, ticks E1/1 and E1/2 commit, E1/3 fails definitively before E1/4, and E1/4 commits. E2/1 then commits. Reopening the database must return **four process rows**, with heap respectively unknown, 80, permission_denied and measured zero. The old 80 stays historical after revocation; it is not overlaid onto E1/1 or E1/4. Replaying E1/2 after reconnect cannot add a fifth row. A simultaneous host B with PID 42/start 100 retains only its own measurements and receipt sequence.

Separately, retain the 950 ms heap observation without revocation: at tick 30,950 its age is exactly 30,000 ms and it remains eligible; at 30,951 heap is stale even if a duplicate frame just arrived. Keep the provider feed alive with new frames that do not refresh heap. A GC observation measured at 30,900 can still supply young count 9 in that snapshot. Live and same-source CLI show unavailable heap and GC 9; History records those acquisition states while its earlier 80 MiB rows remain unchanged. Legacy CLI formats use their existing unavailable representation. A CLI attached to another core/storage scope and the explicit desktop JVM fallback have separate histories; an unavailable same-source endpoint must stay unavailable rather than silently switching scope.

## Regression test specifications for Phase 3

This issue changes documentation only. The following are required future assertions, not tests claimed to pass against the current runtime. Use fake clocks, bounded fixture providers and disposable SQLite databases; compare independently expected values before checking consumer parity.

| Test boundary | Fixture and assertions |
| --- | --- |
| Mode composition and PollMonitoring | Cover all five MonitoringMode variants, explicit JVM fallback, local CLI, SSH and explicit unknown-provenance sockets. Record sample-writer calls per tick: one per accepted process in Local/RemoteBuilds, zero desktop calls in HostGradleLogs/SharedCoreOwnedPersistence/HttpReadOnly. Assert one owner in each storage scope, refusal of a second owner and stop/drain before a fallback transition. Host Gradle build completion writes once without an extra process sample or core log reconstruction. |
| Authorized ingestion | Deliver host A and B with equal PID/start; reuse A's PID with a later start; revoke a grant during a read; replay an old epoch and session. Assert zero cross-joins and zero writes for rejected observations, unchanged independent OS rows and no sensitive payload in diagnostics. |
| Limits | Exercise each byte/row/pool/name/session/entry/decoded-memory limit exactly and one over it. Oversized/malformed frames have no partial effects. Overflow increments a bounded drop reason, retains existing unrelated candidates and permits the next OS tick without waiting. |
| Ordering and partial families | Deliver heap 80 at 950, then duplicate/conflicting 950, then older 900 with a newer frame sequence. Only 950 survives with its original deadline. Permute two eligible providers to check deterministic priority and measured/estimated choice. Give GC 9 without heap, omit a family, then fail it explicitly. Assert the partial and expiry rules above, including the exact 30,950/30,951 boundary and receiver-clock skew. |
| Monitoring to consumers | Replay the worked trace through owner, IPC parser, Live/details, supported CLI projections and reopened History. Assert four retained rows and exact acquisition states/times, zero retroactive changes and no consumer-side provider reselection. A duplicate measurement in a later OS tick is retained in both ticks; duplicate snapshot receipt retry adds zero rows. |
| Commit failures | Fail a sample or metadata insert mid-transaction, then fail commit acknowledgement with the receipt actually committed. Assert rollback in the first case and one batch after lookup/retry in the second. Lookup failure stays unconfirmed; no later write overtakes it. Assert retry/time/queue bounds, visible gap on supersession, unchanged last confirmed receipt and independent lifecycle/build failure status. |
| Restart, retention and compatibility | Restart with the same database/new owner epoch, replay the retired epoch, and replay a receipt after sample retention. No new rows. Commit two different sequences with equal timestamps and an empty snapshot receipt. Upgrade/reopen Go, Kotlin, partial and legacy fixture copies, read through both languages and an older reader, purge metadata atomically, then rehearse disabling ingestion and restoring the prior writer. Original legacy rows/IDs/nulls and CLI golden output remain unchanged. |

Extend `cored/internal/monitoring/coordinator_test.go`, `service_test.go`, `store/store_test.go`, `store/lifecycle_test.go` and shared upgrade/retention fixtures. On Kotlin, extend `PollMonitoringTest`, IPC wiring/identity tests and snapshot parser tests. Command projection goldens remain under the [#907 compatibility gates](907-regression-gates.md). Existing tests establish baseline ownership, durability reporting and timestamp preservation; they do not prove the new mailbox, receipts or migration.

## Open decisions for validation

- Can the signed host supply scoped observations over a private channel without exposing a general write endpoint? If unavailable, keep that provider disabled.
- Which Kotlin and Go schema versions tolerate additive metadata, and how should an operator distinguish persistence gaps from ordinary sampling gaps?
- What memory, latency and storage limits hold under large Bazel builds? Measure queue drops and confirm bounded retry behavior before fixing defaults.
- Which cross-process lease mechanism can both Go and Kotlin acquire, including crash recovery and old binaries that do not understand it? Until validated, require exclusive runtime shutdown for owner transitions and do not enable mixed-version writers.
- Can the negotiated store projection retain every selected family, including pools and code cache, with equivalent Go and Kotlin reads? Do not claim full Live/History parity for fields that lack durable representation.
- How should negotiated health metadata expose per-tick gaps and unconfirmed commits without changing legacy CLI output? Agree the diagnostic surface and the 5-second feed timeout against #903/#906 before implementation.
