# Live host correlation, schema 1

Issue #742 uses the evidence foundation from #739 / merged PR #755 and the
existing host telemetry from #733. Checked against worktree base `930c5037`.

## Retention decision and measured cost

Choose **live-only correlation**, using the host captured in the collector's
current `model.Snapshot`. Do not add host history or change SQLite schemas.
`poll.Collector.Snapshot` already includes `hostSnapshot`; the host cadence is
five seconds by default. `monitoring.Service` retains one process snapshot and a
separate current host view. Only the former is a correlation source.

Inspection of `Store.InsertSnapshotForHost`, `Store.History`, Kotlin's
`WatcherDatabase`, and `Watcher.sq` found no persisted host-snapshot history.
The generic `metric_samples` schema does not establish host history: these
snapshot writers do not insert the captured host metrics there. Existing
historical process rows therefore cannot acquire host context retrospectively.

Measurements on macOS arm64, Apple M4 Pro, using the reproducible fixtures below:

| Measurement | Result |
| --- | --- |
| Serialized captured host fixture | 2,510 bytes |
| Hypothetical 30-minute host retention at 5 s | 360 rows; 903,600 payload bytes |
| Serialized live context with one process | 11,884 bytes |
| Correlation, 100 observed processes | 0.244 ms/op; 824,165 B/op |
| Correlation, maximum 5,000 processes | 12.147 ms/op; 40,633,427 B/op |
| Added database rows, writes, queries, retained snapshots | 0 |

The retention estimate is a JSON payload calculation, **not** a SQLite storage
benchmark; indexes, pages, migration and Go/Kotlin reader costs would be extra.
Live projection has O(n) time and response memory up to 5,000 process rows. The
benchmark excludes JSON serialization and the existing detached snapshot copy.
It is unsuitable for unbounded history joins. There is no new persistent state,
collector, privileged probe, background task or polling cadence. Large live
responses do cost allocation/serialization; this tradeoff is explicit rather
than being charged to permanent storage. A future history implementation needs
its own measured migration, retention, indexed query and compatibility evidence.

## API and time semantics

`GET /v1/processes` adds optional `host_context`, with `schema_version: 1` and
`mode: live_only`. Existing snapshot fields keep their meanings. The native
Go `model.Snapshot` decoder ignores the additive member; Kotlin's
`GoCoreSnapshotParser.parseProcesses` reads the named `processes` array and
ignores other root members. Older servers omit the field. `/v1/host`, history,
reserved `/v1/diagnostics`, capabilities, CLI/TUI and Desktop defaults are unchanged.
No diagnostic rule or causal assessment is advertised by this projection.

The source host ID comes from the monitoring configuration used to persist that
snapshot, not the API connection's separate opaque host identity. Never supply
a historical projection or combine it with the separately refreshed `View.Host`.
The API regression deliberately gives the latter a different thermal state.

All timestamps are Unix milliseconds. The response records the process snapshot,
captured host, evaluation time, alignment window (10,000 ms), and freshness
window (60,000 ms). Alignment bounds are inclusive. Both envelopes must be fresh
and within 10 seconds of each other. Future timestamps are invalid; absent time
is missing. This tolerates the existing independent five-second host cadence
without broadening the two-minute memory-trend gap policy.

Each host/process metric reports its own acquisition/snapshot time, source,
unit, original availability, alignment and freshness. Available values are
exposed only inside the alignment window and at most 60 seconds old. Host
metrics must align with both the captured host and process snapshot. Process
metrics must also align with their own process sample and captured host and
cannot precede process creation. PSS uses `proportional_sampled_at_ms`; an absent
PSS acquisition time is not inferred. Fresh native OS fields without a separate
acquisition timestamp use their process snapshot timestamp and say
`source: process_snapshot`; no heap/JVM cached value is inferred this way.

Alignment states are `matched`, `missing`, `outside_window`, `unusable` (an
ineligible process row), and `invalid_incarnation` (a metric predates creation).
Freshness states are `fresh`, `stale`, `missing`, and `invalid`. Non-available
metrics preserve their availability and have null values, including stale cached
numbers. Empty availability becomes `not_collected`. Missing native process
pointers also become `not_collected`; consult existing `/v1/capabilities` for
platform support. Invalid negative/non-finite numeric values are `probe_failed`.

## Coverage, memory and resource semantics

`observed_process_count`, `aligned_process_count`, `missing_process_count`, and
`rss_contributor_count` expose coverage. Only complete `(host, PID, creation)`
identities with aligned fresh samples count. Duplicate PIDs (including conflicting
incarnations) are excluded. `observed_concurrency` counts aligned observed
processes, not every host process or build lifetime activity; with partial
coverage it is only a lower bound. A fresh empty snapshot reports zero. An
unusable host or over-limit input reports null. Over 5,000 process rows produces
`process_limit_exceeded`, all process coverage missing, and an empty context
process array; the original snapshot remains intact. It never silently truncates.

RSS, Linux PSS, macOS physical footprint, Windows private committed bytes and
swap stay separate byte measurements. `observed_rss_bytes` sums only available
aligned resident bytes and reports its contributor count. It is null with no
contributors or overflow; it never falls back to legacy integer MiB RSS,
footprint or PSS. Shared pages can be counted repeatedly. The permanent
`summed_rss_not_host_attribution` limitation prohibits interpreting this sum as
exact host attribution or subtracting it to infer other users' memory.

Host CPU percent/capacity, swap, native pressure/thermal categories, Linux PSI,
and resource constraint metrics retain native units and scope. Host resource
scope and each process's resource scope are explicit. A cgroup quota of 1.5 cores
and its memory limit remain cgroup values; host CPU capacity does not replace
them. I/O retains logical versus physical disk families as cumulative counters,
with `io_counters_not_rates`; one snapshot cannot establish a rate or reset.
No process command lines, paths, environments or probe output are added.

## Feature verification

From `cored`, using a writable Go cache:

```sh
GOCACHE="$PWD/.cache/go" go test ./internal/analysis ./internal/api ./internal/monitoring ./internal/telemetry -count=1
GOCACHE="$PWD/.cache/go" go test ./internal/analysis -run TestHostContext -bench BenchmarkHostContext -benchmem -benchtime=1s -count=1 -v
GOCACHE="$PWD/.cache/go" go test ./internal/platform -count=1 -v
GOCACHE="$PWD/.cache/go" go test ./internal/tui ./internal/poll -run 'TestHostDetails|TestCollectorHostSnapshotCachesWithinCadence' -count=1
```

Host-context fixtures cover matched, missing, stale, future, current-host/old-
process windows, PSS age/incarnation, cgroup limits, categorical transitions,
unsupported/failing probes, partial concurrency/RSS coverage, identity, duplicate
PID, empty/boundary/over-limit inputs, overflow and non-finite metrics. The API
fixture exercises monitoring, SQLite and response encoding, checks captured
versus refreshed host provenance, and verifies that history gets no host fields.

These focused checks passed locally. The platform suite passed natively on
macOS, observing `normal` memory pressure and `nominal` thermal state with native
sources and timestamps, plus real disk read/write deltas. Its pressure test
requires host access: sandboxed sysctl returned `probe_failed`. Linux cgroup
constraint correlation is covered by portable fixtures; native Linux execution
was not performed on this macOS host. No full Gradle suite was run; the trusted
host performs `./gradlew test` independently.
