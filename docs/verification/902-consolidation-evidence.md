# #902 consolidation evidence and limits

17 December 2026. Source baseline: `9fdb71faceb67e103038ef683d1a8bd8487a56d5`.
Host: macOS Darwin 27.2.0 arm64, Go 1.26.2, Python 3.14, Zulu 17.0.18+8
and 21.0.12+8. No installed JDK 25 was available. No production code, Direct
default, schema, entitlement or dependency changes are part of this spike.

## Decision and evidence status

The [ADR](../architecture/908-consolidation-decision.md) recommends Direct as
the primary distribution while Store is unqualified. Shared collection and UI
are compatible with separate access providers. Full single-install live heap is
not established; a companion is not essential for OS monitoring and is not a
required installation. Missing counter files prevent the proposed file provider
from meeting a general heap requirement. An optional companion does not by
itself fix persistence or remote integration.

This ledger distinguishes current source inspection, local fixtures, historical
reports and pending installed/real-workload tests. #902's empirical acceptance
criteria are **partial**, not complete. Its issue checkboxes must not be inferred
from a green unit test or this architecture proposal.

## Current data flow and JVM trace

All paths below are repository relative; Kotlin basenames identify unique files.

| Boundary | Current source and meaning |
| --- | --- |
| Discovery and acquisition | `cored/internal/poll/poll.go` classifies processes and acquires OS samples. `jvm_schedule.go` schedules eligible probes; `heap/probe.go` prefers jcmd and falls back to jstat. `heap/parse.go` converts used/committed heap separately from configured limits. Cache identity includes PID and start time. |
| Canonical snapshot | `cored/internal/model/process.go` carries `heap_used_mb`, `heap_committed_mb`, `heap_max_mb`, availability and acquisition time alongside CPU/RSS. Missing heap stays unavailable. `monitoring/coordinator.go` attempts persistence and returns live data with a separate persistence error. |
| Persistence and IPC | `store/store.go:InsertSnapshotForHost` writes host-scoped process samples transactionally, including heap and timestamps. `monitoring/ingestion.go` publishes snapshots; the client obtains them through the core API. A failed write cannot establish retained history. |
| Desktop Live and details | `GoCoreSnapshotParser.kt:parseLiveHeap` maps available zero to a value and unavailable heap to an unavailable model, preserving policy reasons. `GoCoreProcessSource` supplies `PollMonitoring`. `LiveMonitorScreen.kt` uses `LiveMetricLabels` for the Live heap cell and the inspector's used/committed fields. The inspector shows `-Xmx` separately as a limit. |
| History | The core's retained process query and Kotlin sample repository read stored fields. `HistoryScreen.kt` also renders build-specific summaries; post-build heap is not a live sample. Detailed pools not stored in process_samples cannot be reconstructed from a current Live row. |
| CLI | `command/remote_client.go` selects local core or remote bridge. `render/render.go` emits model values and retained queries to text/JSON/JSONL/CSV. It must not re-probe heap or substitute RSS. CLI comparison requires the same core/storage scope, not merely the same PID. |

For a JVM PID 42 starting at 1000 on host A, `heap_used_mb=0` with
`heap_available=true` is a valid measured value. Null/unavailable is not zero.
Trace those exact fields and acquisition time through the snapshot, insert,
IPC parser, Live cell and inspector, retained read and CLI projection. The
[#905 worked timeline](../architecture/905-snapshot-persistence.md#worked-acceptance-trace)
specifies late data, duplicate input, failed writes, revoke, reconnect and PID
replacement. It is a proposed acceptance trace, not a newly run UI integration test.

`DesktopLaunchOptions.kt` still defaults Direct to Go, permits explicit sockets
and JVM fallback, and requires Store's signed bundled core. `MonitoringMode.kt`
preserves Kotlin ownership for local/fallback samples, core ownership for the
shared path, and host-owned granted logs without a second process-sample writer.
StoreLogs resolves its bookmark in the desktop; a child does not automatically
gain the desktop's dynamic file grant.

The historical build 9 `StoreHeap.kt`, `share_heap.go` and `shared_metrics.go`
are **absent** here. The [Phase 1 audit](902-phase-1-architecture-audit.md) describes
their post-persistence desktop merge and Settings-only SSH list. Do not interpret
that audit's build 9 line numbers as current files or introduce those paths into
Direct. Retain separately reviewed parser fixes and numeric allowlisting;
migrate enrichment to the canonical owner before persistence; retire the second
list, duplicate metric wire model and mismatch collector launcher only after a
qualified replacement exists. No prototype removal is performed in this spike.

## Access and enforcement inventory

| Executor / entry point | Current restriction and proposed boundary |
| --- | --- |
| Build metadata | `build.gradle.kts` embeds distribution in Kotlin resources and Go ldflags. Go `distribution/policy.go` restricts exactly `APP_STORE`; it is not a runtime UI flag. Proposed fail-closed handling of unknown channels is not current behavior. |
| Kotlin policy | `CapabilityPolicy.kt` gates JVM diagnostics, termination, commands, SSH, stdio MCP, relaunch and GitHub updater. Store local HTTP MCP is separately allowed. `Main`, `WatcherService`, `McpServiceController`, MCP servers, `RelaunchCommand`, updater and installer enforce their respective operations. |
| Go acquisition | `poll/jvm_schedule.go`, `heap/probe.go`, `heap/flags.go` reject Store probes before scheduling, tool lookup or execution. A grant for files cannot authorize Attach or commands. |
| Go effects | `remote/dial.go`, `cmd/daemonitor-cored/main.go:runRemoteBridge`, `command/observe.go`, `tui/terminate.go`, `bootstrap/start_unix.go` and `start_windows.go` enforce restrictions independently of UI. Remote frame policy rejects mutations even for a Direct client. |
| Kotlin bootstrap and storage | `GoCoreBootstrap.kt`, `AppStoreCore.kt`, `StoreCoreBootstrap.kt`, `DesktopLaunchOptions.kt` and `AppDirectories.kt` protect bundled core identity, launch overrides and container endpoints. `DatabaseFilePrivacy.kt` handles channel-specific database privacy. |
| Grants and transports | Retain host-owned `StoreLogs.kt` / `GradleLogAccess.m` read-only bookmarks. Proposed heap grants and embedded SSH require separate providers and approval evidence. Neither inherits permission from a Gradle log grant. |

The [capability matrix](../architecture/904-capability-providers.md#current-behavior)
maps Gradle daemons/workers, Kotlin, Amper, JVM/native Bazel and Xcode. Each uses
shared CPU/RSS semantics. Only detected supported JVMs qualify for heap/GC/metaspace;
native Xcode remains useful through CPU, RSS, runtime, ancestry and project/build
attribution without JVM metrics. Native builds must not prompt for a JVM grant.
Log coverage is independently source-specific; a Gradle grant does not provide
Bazel BEP or Xcode activity input. Existing standalone Swift fixture evidence in
[Store phase 1](../store-phase1-monitoring.md) is not full Xcode project validation.

Keep `unsupported`, `blocked_by_policy`, `permission_required`,
`permission_denied`, `missing`, `failed`, `stale`, `unknown` and measured zero
distinct as specified in [#903](../architecture/903-metric-contract.md).
Identity, units, source time, expiry, redaction and the single writer remain
shared; OS access, grant ownership and transport have separate implementations.

## Retained G1 proof: accuracy and availability

[Source and run instructions](../../scripts/spikes/store-heap/README.md) are
retained so this observation can be repeated. The reader uses jvmstat's **file
protocol**, reading only the fixture's own file and three numeric counters. No
Attach or JMX connection is used for this reader; MXBean runs inside the fixture.
This is an unrestricted reference control, not a native Store implementation.

| JDK | Retained allocation MiB | MXBean used bytes | File counter sum bytes | Absolute error |
| --- | ---: | ---: | ---: | ---: |
| Zulu 17 | 8 | 10719624 | 10719624 | 0 |
| Zulu 17 | 24 | 27546264 | 27546264 | 0 |
| Zulu 17 | 48 | 52711048 | 52711048 | 0 |
| Zulu 21 | 8 | 10664104 | 10664104 | 0 |
| Zulu 21 | 24 | 27489704 | 27489704 | 0 |
| Zulu 21 | 48 | 52655264 | 52655264 | 0 |
| JDK 25 | — | Not run | Not run | Inconclusive |

Availability: 3/3 enabled-file observations on each tested JDK, **0/1** file
availability with `-XX:-UsePerfData` on each JDK despite nonzero MXBean heap.
Accuracy: 6/6 available steady-state pairs within max(2 MiB, 5%), all exact here.
Do not pool disabled-file cases into the accuracy denominator or omit them from
the availability report. These tiny fixtures are not workload coverage estimates.

Each JDK run passed three tests and explicitly skipped the separate Direct
control using `SPIKE_DIRECT_CONTROL=0`. Earlier attempts at external jcmd timed
out; the worktree's absolute temporary path exceeds macOS's Unix socket budget.
No live Direct-versus-file parity result follows. The default proof includes
that control for a suitable short-path environment. Existing Go parser/probe
fixtures validate Direct semantics separately; they cannot fill this empirical gap.

Missing-file behavior is tested directly. Production tests cover cache times and
PID reuse. Revoked bookmarks, unlinked files during real builds, busy-G1 sampling,
JDK 25, alternate collectors and the installed sandbox have **not** been tested
by this proof. The earlier ADR's Temurin/JDK 25 and bookmark observations have no
retained harness here and are not counted as reproduced results.

## Remote trace and evidence

Direct Connections selects an alias in `WatcherService`, starts `SshFrames`,
validates `RemoteHealthSession`, then supplies the selected host's process,
diagnostic, lifecycle and retained queries to the existing views. Go CLI follows
`remote.DialSSH` and `command/remote_client.go`. OpenSSH runs the fixed
`daemonitor-cored remote-bridge` command with batch mode, strict host-key checks,
no key updates, no agent forwarding and cleared forwarding. It preserves existing
alias/config behavior. This spike reads no user SSH configuration or credentials.

Embedded SSH would replace only the transport and credential owner, then use
those same host sessions. A Store profile needs explicit verified host identity,
supported authentication, outgoing entitlement and bounded read-only frames.
It cannot promise arbitrary OpenSSH ProxyCommand/agent/config compatibility.
The proposed [#906 scenarios](../architecture/906-ssh-sessions.md#failure-and-acceptance-scenarios)
require changed-key rejection before credentials, fresh identity on reconnect,
version mismatch rejection, clock skew and generation cancellation. Identical
PID/start on hosts A and B remains distinct by host; alias is not identity.
No secret, raw key, SSH stderr or command line belongs in a snapshot or export.

Current local results cover alias argument safety, read-only frame rejection,
version mismatch and session/core replacement. Two in-process bridge tests cover
concurrent reads and reconnect, not authenticated SSH or identical PIDs on two
real hosts. Changed-key live tests were not run: the existing sshd test reads
user known_hosts and creates key material, outside this task's credential boundary.
No embedded client has been qualified or enabled. The historical loopback
handshake cannot establish remote process-to-Connections-to-Live support.

## Focused regression checks

The following production tests were used unchanged. No production behavior
changed, so no new production regression assertions are needed. The new live
proof includes its own accuracy, availability and missing-file assertions.

```sh
go -C cored test -count=1 ./internal/heap ./internal/distribution ./internal/poll \
  -run 'Test(ParseJstatGC|ParseJcmdHeapInfo|ProberMeasurementTimesAcrossCacheRefreshAndPIDReuse|ProbeFamilyRejectsWrongIncarnationBeforeTools|ProberSupplementsJcmdHeapSampleWithJstatGCTimes|StoreCollectorKeepsOSMetricsWithoutStartingJVMWorkers|StoreBackendEntryPointsRejectBeforeSideEffects|ChannelContract)$'
go -C cored test -count=1 ./internal/monitoring ./internal/store ./internal/render ./internal/command ./internal/remote \
  -run 'Test(PollDistinguishesLiveDataFromDurability|FailedCollectionDoesNotPersistFabricatedSamples|FrameTransportRejectsMutationsBeforeAWrite|OpenSSHArgsRejectInjection|AllowlistRejectsMutationsAndBypasses|HostRejectsAnExplicitSocketAndObserve|BindRemoteClientRejectsADifferentProductVersion|.*Heap.*|.*JSON.*|.*CSV.*)$'
./gradlew --offline --no-daemon \
  :core:test --tests '*CapabilityPolicyTest' --tests '*GradleDaemonHomeAccessTest' \
  --tests '*PollMonitoringTest' --tests '*LiveMetricLabelsTest' \
  :core-ipc:test --tests '*GoCoreSnapshotParserTest' --tests '*RemoteHealthSessionTest' \
  --tests '*RemoteLifecycleTest' \
  :test --tests '*DesktopLaunchOptionsTest' --tests '*SshFramesTest'
```

Results: the first Go selection passed across three packages. The second passed
16 tests/subtests, including persistence failure reporting, rendering and frame
policy. Kotlin passed 50 tests (core 20, core-ipc 18, desktop 12), zero failures
or skips. The cached Gradle 9.6.1 executable matching the wrapper was used with
an offline, private copy of caches. Gradle initially failed to open its lock
socket in the execution sandbox; the same focused invocation passed when local
socket access was allowed. All generated outputs/caches were removed afterward.

`TestConcurrentLocalAndBridgeReadsKeepIdentity` and
`TestBridgeReconnectKeepsCoreIdentityAndDropsTheOldSession` initially failed
because the absolute socket path was too long. They were rerun from the remote
package with a short **relative**, worktree-contained TMPDIR and local socket
permission. Both passed with zero skips. They do not require SSH keys. This is
a runner adjustment, not a production fix. To reproduce without changing the
worktree's long absolute path, compile the package test binary with
`go -C cored test -c -o "$PWD/.spike-902/remote.test" ./internal/remote`, then run
it from `cored/internal/remote` with `TMPDIR=../../../.spike-902/tmp` and
`-test.run '^Test(ConcurrentLocalAndBridgeReadsKeepIdentity|BridgeReconnectKeepsCoreIdentityAndDropsTheOldSession)$'`.
Remove the binary and temporary directory after the check.

The [#907 plan](../architecture/907-regression-gates.md) remains the migration
gate for golden text/JSON/JSONL/CSV output, flags and exit codes, SSH aliases,
local controls, JVM fallback, Linux/Windows builds and native Xcode. This run
does not claim that full matrix passed. Keep the known mixed-Bazel baseline
failure visible; no full poll or repository suite was run. The trusted host
reruns `./gradlew test` before committing.

## Required installed evidence before reconsidering Store

- Complete JDK 17/21/**25** comparisons with matched Direct samples and realistic
  Gradle, Kotlin, Amper and JVM Bazel workloads. Include absent/unlinked/disabled
  files and PID replacement; report accuracy and availability separately.
- TestFlight-only: clean install without companion/system JDK, actual signed
  helper identity and container paths, granted numeric input transfer, restart,
  moved/replaced folders, bookmark restore/revoke and late reads after revoke.
  Confirm Quit stops helpers and Apple-managed updates cause no GitHub traffic.
- Real remote host: authenticated process through Connections, Live, details
  and History; changed keys, reconnect, incompatible core, identical local/remote
  PIDs and no credential leakage. Compare embedded SSH against existing aliases.
- Real Xcode project plus concurrent Bazel/Gradle builds, attribution and useful
  CPU/RSS when JVM metrics are unsupported. Run Direct desktop/CLI and non-macOS
  gates, schema compatibility and database-copy rollback checks from #907.

No TestFlight upload, public submission, companion installation, issue mutation
or production migration is authorized or performed by this spike.
