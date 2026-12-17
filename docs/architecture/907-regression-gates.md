# Phase 2 · Protect Direct desktop, CLI and platform behavior

[Task #907](https://github.com/cdsap/daemonitor/issues/907) under [#902](https://github.com/cdsap/daemonitor/issues/902). This is a proposed Phase 3 test plan. Passing existing unit tests alone does not qualify a release.

## Freeze the baseline

Compare the same inputs on origin/main at c92e5447 and each immutable candidate SHA. Retain e247276 as the build 9 comparison for experimental behavior. Identify the last released binary by digest separately. Use clean independent homes, socket endpoints and copies of one sanitized database per run. Stamp the correct versions. Record OS, architecture, logical CPUs, toolchains, collector cadence, workload, grants, transport, source clock, commit, binary digest and exact commands. Use matching client and collector versions except in rejection tests.

Run the existing CI matrix in `.github/workflows/ci.yml`. Keep native macOS, Linux and Windows desktop tests and package launches, Linux arm64 Go coverage, architecture checks and race tests. Exercise Windows named pipes and Unix sockets on their own platforms. No new macOS dependencies, permission prompts or mandatory helper in Direct builds. A skipped platform or fixture is missing evidence.

## Contract checks on every change

| Surface | Inputs and pass condition |
| --- | --- |
| Direct desktop | Exercise default Go, supported JVM fallback and explicit socket separately. Preserve startup selection, settings, existing database reads, update and relaunch policy. Verify permitted local control on a disposable fixture and refusal for stale PID, remote and unauthorized targets. |
| CLI entry points | Compare help, defaults, flags, filters, noninteractive output and interactive top. Assert exit 0 for success, 1 for an unreachable explicit endpoint with autostart disabled, 2 for usage errors, 3 for a watch RSS threshold reached exactly. Keep stdout and stderr separate. Any additive command needs explicit review. |
| CLI contracts | Replay fixed IPC responses through ps, history, builds, diagnose, lifecycle, sessions and export in supported formats. Compare plain output with fixed width and color, exact CSV headers, order, escaping and precision, JSON key sets, types, omission versus null, and JSONL record boundaries and ordering. Include malformed arguments and legacy fields. Allow normalization only for documented volatile IDs, paths and clocks with consistent replacements. Preserve redaction. |
| Snapshot and storage | Replay equal PID/start on two hosts, process reuse, late observations, collector restart, duplicate frames and failed writes. Compare the selected row in Live, details, CLI and reopened History using [#903](903-metric-contract.md). Require one durable row per accepted sample when storage succeeds, explicit failure otherwise. No duplicate writers, negative deltas or cross-host data. |
| SSH | Keep OpenSSH aliases and existing read-only commands. Verify matching host across Connections, Live and History. Reject changed keys, version mismatch, switched identity and mutation before side effects. Simulate skew, frozen snapshots and disconnect. Return to local monitoring without stale remote rows. |
| Store restrictions | Execute all [#904 negative cases](904-capability-providers.md#negative-test-specifications-for-907) at executable boundaries, including CLI overrides, launchers, MCP transports and delayed reads after revocation. Require zero forbidden tool lookups, spawns, signals, connections, writes or sensitive diagnostics. |

Extend command/export_format_test.go, command/remote_client_test.go, remote/policy_test.go, monitoring/lifecycle_test.go and distribution/policy_test.go under cored/internal. Use GoCoreSnapshotParserTest, RemoteHealthSessionTest and CapabilityPolicyTest for corresponding Kotlin assertions. Preserve old output with a separately reviewed exception for any intended correction. Never refresh goldens to silence unexplained differences.

## Workloads and expected observations

1. Gradle daemon, isolated TestKit home, Kotlin daemon and workers. Test concurrent builds, approved logs, absent files and relaunch. Replay the [GC fixtures](../verification/902-phase-2-contract-checks.md) on jcmd plus jstat and jstat alone. Expect normalized young 8, full 2 and concurrent 3. Total remains unavailable. A null-to-null comparison cannot count as success.
2. Amper launcher with short-lived JVM children. Identify each process separately. Reject recycled PID observations. Record missed lifetimes separately from missing metrics for observed processes.
3. Mixed Bazel server, JVM workers, native workers and tests. Resolve the embedded JDK for the server with spaces in its path. Native workers retain OS metrics and incur zero JVM lookups.
4. Native Xcode build service and compiler on a Mac. Verify CPU and RSS against controlled inputs, including measured zero. JVM metrics are unsupported. No JVM onboarding or probe is triggered.
5. For G1 on JDK 17, 21 and 25, compare time-aligned used heap against in-process MXBean. Per workload and JDK record eligible observations, available pairs, missing reasons and errors. Proposed accuracy threshold from [the heap spike](908-consolidation-decision.md#phase-3-evidence-and-gates) is at least 95% of paired observations within the larger of 2 MiB or 5% of reference. Report coverage separately as available pairs divided by eligible observations. Require all deterministic supported cases, zero false attribution and no Direct coverage loss on matched fixtures. Report absent or disabled counters explicitly. No pairs means inconclusive. Agree a real-world Store coverage minimum in #908 before accepting parity.

## Isolate the existing Bazel failure

The [Phase 1 audit](../verification/902-phase-1-architecture-audit.md) observed empty JDK paths on both revisions. Repeat on each host with the same load and toolchain. From cored run the following.

```sh
go test -json -count=20 -run '^TestSnapshotMixedBazelJVMAndNativeProcesses$' ./internal/poll > mixed.json
go test -json -count=1 ./internal/poll > poll.json
```

Keep both exit statuses and every run. Compare a deterministic argv fixture through bazelEmbeddedJDKDir with the live path at poll/bazel_probe_test.go:122. Instrument launch readiness, PID lifetime, process lookup, argv read, classification and timeout separately in poll/bazel_jdk.go. Record sanitized stage outcomes and elapsed times. A failing baseline needs its own defect and owner. A new signature or increased failures blocks the candidate pending attribution. No blanket retry pass or silent exclusion.

## Release evidence and rollback

Reuse [#749](https://github.com/cdsap/daemonitor/issues/749) and [1.5.0 measurements](../verification/1.5.0/README.md) for matched workload and SSH overhead methodology. Repeat baseline and candidate with the same sampling windows, recording CPU, RSS, query latency and network bytes. Report median and tail changes and noise across repeated runs. Escalate unexplained increases for review before rollout. Keep diagnostic classifications and false positives visible.

Require a signed installed TestFlight run for sandbox claims. Record clean install without companion, update, app restart, grant restore, replaced folder, revocation, missing counters, host switches and disconnection. Keep sanitized results, schema diffs and artifact hashes by SHA. Phase 2 authorizes no upload.

Stop promotion for any contract failure, credential exposure, forbidden action, host contamination, corrupt history or missing required evidence. Revert the affected provider or transport to the previous verified implementation. Keep Store restrictions active. Verify backward reads on a database copy before binary rollback. If incompatible, stop writes and test recovery on a copy before restoring service. Rerun affected gates and attach evidence to #908.

## Phase 2 baseline evidence · 17 December 2026

Checked the existing implementation on macOS arm64 with Go 1.27.5 and JDK 21. These results predate the proposed [single writer](905-snapshot-persistence.md) and [SSH session contract](906-ssh-sessions.md).

| Existing suite at e247276 | Passed |
| --- | ---: |
| Go monitoring, store | 14 + 56 |
| Go remote, distribution | 21 + 2 |
| Go command, render | 54 + 23 |
| Kotlin PollMonitoringTest, SshAliasTest | 12 + 2 |
| Kotlin RemoteHealthSessionTest, RemoteLifecycleTest | 2 + 1 |
| Kotlin HostDirectoryTest, SshFramesTest | 3 + 4 |

Go counts are top-level test functions. No top-level skips or failures. Kotlin reports 24 tests and no skips or failures. The live sshd negative test used loopback. This run excluded the mixed Bazel poll suite.

```bash
(cd cored && go test -count=1 ./internal/{monitoring,remote,command,render,distribution,store})
./gradlew --offline :core:test --tests '*PollMonitoringTest' --tests '*SshAliasTest' \
  :core-ipc:test --tests '*RemoteHealthSessionTest' --tests '*RemoteLifecycleTest' \
  :test --tests '*HostDirectoryTest' --tests '*SshFramesTest'
```

### CLI differential check

Used the two binaries from the [Phase 1 comparison](../verification/902-phase-1-architecture-audit.md). A disposable Unix socket served a fixed health response for version 1.5.1 and one snapshot at 1700000000000 ms. The rows were a Gradle daemon (PID 42, 150 MiB RSS, measured zero heap) and native Xcode process (PID 45, 11 MiB RSS, unavailable heap). Both clients used an explicit socket and disabled autostart.

| Command case | Observed on both revisions |
| --- | --- |
| ps with plain, json, jsonl or csv | Exit 0. Byte-identical stdout and stderr for each format. JSON kept heap zero distinct from null. |
| ps against a missing socket | Exit 1. Same error and empty stdout. |
| ps --format invalid | Exit 2. Only the added companion and share-heap help entries differed. |
| ps --watch --fail-on-rss 150 | Exit 3 at equality. Both streams identical across revisions. |

This checks projection from the same synthetic data. It cannot establish that two real collectors produce equivalent input, that remote credentials work, or that installed Store permissions survive relaunch.
