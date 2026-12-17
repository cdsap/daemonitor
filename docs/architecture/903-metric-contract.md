# Shared process metrics and identity

Design proposal for [#903](https://github.com/cdsap/daemonitor/issues/903) under [#902](https://github.com/cdsap/daemonitor/issues/902). Applies to Direct, Store, desktop JVM fallback and CLI. The examples specify expected behavior for validation. This document changes no released schema or probe.

## One observation, several consumers

The collector responsible for the selected host resolves observations before publishing a snapshot. The designated writer in #905 persists that same result. Desktop and CLI format the result without reselecting providers, recomputing totals or joining supplementary samples. A trusted adapter binds a provider to its authorized host and allowed fields. An SSH alias is a display label. A helper cannot supply a host identity merely by asserting one in a payload.

| Concept | Proposed contract |
| --- | --- |
| Process incarnation | Stable host_id, positive pid and OS start_time_ms in Unix milliseconds. Require exact equality and compatible runtime classification. Unknown host or start permits display of the source row alone. Never cross-join or compute deltas from it. |
| Producer epoch | Pin core_instance_id for the connection after version and identity checks. A new core requires a new authenticated session, cache invalidation and a fresh baseline. The same surviving process keeps its incarnation across epochs. Reject delayed frames from prior epochs. |
| Snapshot | Source sampled_at_ms plus monotonically increasing sequence per epoch. Duplicates never refresh age. Drop out-of-order updates. Clear live state on process exit, host switch or disconnect. Retained observations remain historical. |
| Family | OS, heap, GC, metaspace, memory pools and code cache each carry provider, measured_at_ms, freshness budget and quality (measured or estimated). Capture the measurement clock at acquisition. Transport and provider are separate dimensions. |
| Field | Typed value and unit only when available, otherwise a state and bounded reason identifier. Use an explicit observation for a measured zero. Exclude raw command lines, logs, credentials and tool output from reasons. |

Use [#904 provider outcomes](904-capability-providers.md) per field. **available** includes zero. **unsupported** covers incompatible runtimes or layouts. **blocked_by_policy** bars an operation in this build. **permission_required** means a grant is needed. **permission_denied** records a refused or revoked grant. **missing** covers absent input such as an unlinked counter file. **failed** covers probe timeouts, malformed records and invalid values. **stale** means the observation expired. **unknown** includes old payloads lacking evidence and CPU before its second sample. Disconnection is session state. It invalidates current values without inventing zeroes or rewriting history.

### Proposed sample shape

This is a logical contract for implementation review, not a new IPC payload. A sample is keyed by `(host_id, pid, start_time_ms, core_instance_id, sequence)`. The first three fields identify the process; the last two identify the owner's publication. Each family observation also identifies its collector instance, provider/source, source clock domain and measurement time. A transport such as SSH is not a metric source. Supplementing a jcmd heap with jstat GC therefore produces two observations, even when one poll publishes them together.

```text
sample:
  process: {host_id: host-A, pid: 42, start_time_ms: 1000}
  owner: {core_instance_id: core-A, sequence: 17, sampled_at_ms: 1000000}
  families:
    heap:
      collector_instance_id: collector-A
      source: jcmd.GC.heap_info
      clock_domain: host-A/core-A
      measured_at_ms: 980000
      freshness_budget_ms: 30000
      quality: measured
      fields:
        used: {state: available, value: 64, unit: MiB}
        committed: {state: available, value: 256, unit: MiB}
        maximum: {state: missing, reason: maximum_not_reported}
    gc:
      collector_instance_id: collector-A
      source: jstat.-gc
      clock_domain: host-A/core-A
      measured_at_ms: 995000
      freshness_budget_ms: 30000
      quality: measured
      fields:
        young_count: {state: available, value: 0, unit: events}
        full_count: {state: available, value: 2, unit: events}
        total_count: {state: missing, reason: total_not_reported}
```

Every available field has a value and unit; every unavailable field has a state and bounded reason and no current numeric value. Raw retained evidence may be kept separately when a live field becomes stale. Counts use events, durations use seconds (legacy aliases use milliseconds), CPU uses host-normalized percent and cores, and resident memory uses bytes with a whole-MiB legacy projection. Pool values retain their reported unit. The collector instance identifies the sampling lifetime, separately from the snapshot owner's epoch; invalidate its delta baseline when either changes. Providers on another clock must supply source snapshot time in that same clock domain, bound by the trusted adapter. Never subtract their measurement time from the owner's wall clock.

### Selection and expiry

1. Exclude inapplicable and unauthorized providers before sampling. A denial for one source must never enable another source prohibited by policy. A native process has unsupported JVM fields regardless of OS sampling permissions.
2. Require valid identity and finite nonnegative measurements. For a source snapshot S and measurement M, require process start ≤ M ≤ S when those times share a clock domain. Use source age S − M at receipt. Given budget B and receiver monotonic receipt R, the deadline is R + max(0, B − (S − M)); stale begins at or after that deadline. A repeated measurement cannot extend its remaining budget. Track the earliest deadline for a given collector, provider, epoch, incarnation, family and measurement. Receiver wall-clock changes cannot affect this deadline. A source clock rollback invalidates age evidence and requires a new baseline. Use a bounded transport timeout and expire a stalled feed. Source age alone cannot bound initial transit delay.
3. Prefer a fresh eligible observation over stale data. Among fresh observations, prefer measured over estimated. Within one source clock and quality choose the newest measurement; across clocks choose the greatest remaining freshness budget, never compare raw timestamps. Break ties with configured provider priority, retaining the current provider when still tied. Keep heap used, committed and maximum from a single observation. Keep GC counts and times together. Preserve gaps inside a family. An independent GC measurement survives absent heap. If no eligible sample exists, report the highest-priority permitted provider’s actionable outcome, or the policy denial if none is permitted with provider-specific fallback reasons available for diagnostics.
4. For the prototype's 30,000 ms JVM budget, a measurement at 980,000 in a snapshot at 1,000,000 has 10,000 ms left regardless of the Mac's clock. At elapsed 10,000 ms it is stale. A replay at 9,000 ms cannot extend it. A newer GC observation retains its own deadline. Historical records preserve the acquisition state and time. Do not expire historical evidence when rendering it later.

## Boundary mapping

Names in the middle column are existing Go model JSON tags used by IPC and machine output where already emitted. Keep CLI formats, field omission, precision and column order stable. New state metadata needs a negotiated version before exposure. JSON null, absent keys and empty CSV values retain their legacy representation. A legacy row cannot establish validity from a default numeric value alone.

| Metric and source | Go / IPC | Kotlin and presentation |
| --- | --- | --- |
| Process CPU | cpu_percent, cpu_cores_used | cpuPercent is 100 × CPU seconds delta / wall seconds / logical CPUs. Two CPU seconds in one second on eight CPUs gives 25% and two cores. No baseline means unknown. |
| Resident memory | rss_memory_mb | rssMemoryMb is whole MiB from resident bytes. Keep subtree RSS separate. A missing platform reading currently defaults to zero in poll.go. Preserve the legacy projection and use availability evidence in the new contract. |
| Heap | heap_used_mb, heap_committed_mb, heap_max_mb, heap_available, heap_sampled_at_ms | liveHeap.usedMb, committedMb and maxMb. Keep max_heap_mb and min_heap_mb as configured maxHeapMb and minHeapMb. Validate reserved capacity semantics before claiming a measured maximum. Never substitute RSS, committed or Xmx. |
| GC events | young_gc_count, full_gc_count, concurrent_gc_count, total_gc_count | youngGcCount, fullGcCount, concurrentGcCount, totalGcCount. FGC also populates old_gc_count for compatibility. Use the old alias only when the full count is absent and semantics are known. |
| GC durations | young_gc_time_seconds, full_gc_time_seconds, concurrent_gc_time_seconds, total_gc_time_seconds | Corresponding Kotlin camelCase fields. Preserve young_gc_time_ms and old_gc_time_ms as truncated milliseconds for YGCT and FGCT. GCT is a reported duration. Never sum overlapping counters or infer an event total. |
| Metaspace | metaspace_used_mb, metaspace_committed_mb | metaspaceUsedMb and metaspaceCommittedMb from MU and MC. Missing capacity remains unavailable. |
| Pools and code cache | memory_pools, code_cache, jvm_sampled_at_ms, jvm_advanced_sampled_at_ms | The Go family time map (jvm_sampled_at_ms) is distinct from the scalar jvmAdvancedSampledAtMs parsed by Kotlin. memoryPools and codeCache preserve pool name, source and each raw value's unit. Keep peak and maximum distinct. Never treat a missing pool list as zero use. |

Keep signed 64-bit counts and timestamps. Preserve source precision until conversion. For existing HotSpot KB inputs, sum eligible components in KiB before truncating to whole MiB once. An absent required component makes the aggregate unavailable unless the validated layout explicitly excludes it. A measured 512 KiB projects to 0 MiB and remains available. Never round a missing field into that result.

### Existing boundaries and proposed additions

The Kotlin names for explicit full, concurrent and total counts in the mapping above are **proposed**. In this checkout `GradleProcess` and `GoCoreSnapshotParser` carry young and old counts and the four durations, but do not carry those three explicit counts. Go `poll.applyJVMProbes` forwards all three to `model.Process`; loss can therefore occur both before serialization (jcmd supplement) and after serialization (Kotlin decoding). The per-family `jvm_sampled_at_ms` map also needs a Kotlin representation; the advanced scalar timestamp cannot replace it.

| Boundary | Required projection and compatibility |
| --- | --- |
| Go heap → poll → model | Heap used/committed/max stay nullable and distinct from configured Xmx/Xms. Forward each GC count and duration independently, together with its family timestamp and source. Do not let a successful heap probe hide absent GC fields. |
| IPC JSON → Kotlin | Preserve nullable values and raw pool units. Add negotiated availability/provenance and explicit count mappings in Phase 3. Older payloads remain decodable with unknown evidence; do not treat a default zero or a snapshot timestamp as proof of acquisition. |
| CLI JSON and NDJSON | Serialize the existing Go tags, including explicit counts and nested pools/code cache where already present. Freeze null versus omitted keys and numeric precision. Only a negotiated format may expose new metadata. |
| CLI process CSV | Keep the existing header order: RSS uses `rss_mb`; heap, metaspace, young/old counts and all four seconds-duration fields keep their current columns. Explicit full/concurrent/total counts and pools/code cache currently have no columns. Do not silently append them as part of parity work. |
| CLI history CSV and text/TUI | History CSV exposes a subset including RSS, used/committed heap and acquisition times. Text/TUI also intentionally expose subsets. Assert existing formatting and unavailable markers, without requiring every metric to become a new column. |

For the baseline Direct probe, jcmd supplies heap and its metaspace observation when valid; jstat supplements the GC family and supplies heap/metaspace/pools when jcmd fails. Each actual acquisition keeps its own time. A jstat GC supplement does not replace a valid jcmd heap, backfill its missing maximum, or relabel GC as jcmd. Selection between other authorized providers follows the freshness rules above; policy restrictions always apply first. Jstat pools M and CCS are not extra heap regions, and metaspace/class-space or old/full aliases must never be summed into overlapping totals. A heap maximum requires an explicit maximum with validated collector semantics; committed, reserved and configured limits remain separate evidence.

## Acceptance cases for Phase 3

Run identical fixtures through Go model serialization, IPC decoding, Kotlin model, desktop views, retained reads and supported CLI formats. Assert expected values and availability independently before comparing consumers. Check unchanged legacy snapshots against golden outputs. These are test specifications, not results.

| Fixture | Required assertions |
| --- | --- |
| jcmd plus jstat | G1 total 262144K, used 65536K, no maximum. jstat YGC 7, FGC 2, CGC 1, YGCT 0.250, FGCT 0.125, CGCT 0.050, GCT 0.375. Expect 64/256 MiB, maximum missing, counts 7/2/1, old alias 2, legacy times 250/125 ms and reported total duration 0.375 s. Event total stays missing. |
| jstat only | S0U/S1U/EU/OU = 0/1024/2048/5120 KiB and capacities 1024/1024/4096/10240 KiB. MU 3072, MC 4096. Expect heap 8/16 MiB, metaspace 3/4 MiB. FGC 0 is available. Missing CGC is unavailable. Preserve individual pool units. Removing OU invalidates the aggregate. |
| Partial probe | Heap times out while fresh GC reports YGC 9. Heap failed, GC 9. An expired heap cannot shadow a newer authorized sample. Revoking a grant invalidates that provider's live values immediately. |
| Permissions and layout | Distinguish unselected folder, refused grant, absent file, corrupt header and unsupported layout. A Store restriction on attach remains blocked even with a file grant. Native Xcode or Bazel processes retain OS metrics and unsupported JVM fields. |
| Identity and time | Two hosts with PID 42 and start 1000 stay separate. A replacement PID 42 starting 2000 rejects prior samples. Restart the collector, replay the old epoch, skew remote time by four days, repeat frozen snapshots and disconnect. Assert no cross-host merge, duplicate write or spurious zero. |
| Legacy and deltas | A prior payload without full count may use documented FGC alias. Missing fields stay unknown. A counter falling from 9 to 2 resets the baseline. Compute no negative delta and no delta across provider or epoch changes. |

The [field-level test vectors](../verification/902-phase-2-contract-checks.md#phase-21-field-level-test-specifications) expand these scenarios with independent expected values, precise expiry boundaries and downstream omissions. Phase 2 adds specifications only; it does not add passing tests that encode today's count loss as the desired behavior.

## Current probe evidence

A temporary Go test overlay exercised SampleFor using jcmdHeapInfoFixture and jstatGCFixture. These observed values describe the existing probe paths and differ from the proposed acceptance fixtures above.

| Path | Young | Old alias | Full | Concurrent | Total |
| --- | ---: | ---: | ---: | ---: | ---: |
| jcmd plus jstat supplement | 8 | 2 | null | null | null |
| jstat alone | 8 | 2 | 2 | 3 | null |

The old alias can mask the absent full count in the UI. The missing concurrent count cannot be recovered from it. Neither path supplies a total count.

## Source references and open questions

At build 9 (e247276), see cored/internal/model/process.go lines 55–90 and 116–123, poll/poll.go lines 47–61 and 291–293, heap/parse.go lines 421–496, heap/probe.go lines 526–539, render/render.go lines 66–135 and GoCoreSnapshotParser.kt lines 290–301 and 338–361. The jcmd supplement drops explicit full and concurrent counts even though jstat parses them. The companion's shared_metrics.go lines 61–63 currently conditions all local metrics on fresh heap. Both need separate fixtures. See the [Phase 1 audit](../verification/902-phase-1-architecture-audit.md).

Before implementation, decide how to negotiate metadata for older collectors, which per-family budgets fit each cadence, whether historical rows need a provenance migration, which collectors can report a defensible event total, and which counter layouts qualify as measured after validation. Keep unknowns explicit until those decisions are recorded.

Also decide how to establish stable host identity across reboot and clone, how OS process-start precision is preserved without false matches, how third-party source clocks are bound and rollback is detected, and which configured provider order applies to each channel. The sample shape and 30-second example are proposals; they do not authorize a schema migration or a new default cadence. A missing or ambiguous start identity must continue to prevent joining until this is resolved.

See [cross-contract checks and baseline evidence](../verification/902-phase-2-contract-checks.md).
