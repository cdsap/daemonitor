# Phase 2 · Protect Direct desktop, CLI and platform behavior

[Task #907](https://github.com/cdsap/daemonitor/issues/907) under [#902](https://github.com/cdsap/daemonitor/issues/902). This is a proposed Phase 3 test plan. Passing existing unit tests alone does not qualify a release.

## Freeze the baseline

Compare the same inputs on origin/main at c92e5447 and each immutable candidate SHA. Retain e247276 as the build 9 comparison for experimental behavior. Identify the last released binary by digest separately. Use clean independent homes, socket endpoints and copies of one sanitized database per run. Stamp the correct versions. Record OS, architecture, logical CPUs, toolchains, collector cadence, workload, grants, transport, source clock, commit, binary digest and exact commands. Use matching client and collector versions except in rejection tests.

Run the existing CI matrix in `.github/workflows/ci.yml`. Keep native macOS, Linux and Windows desktop tests and package launches, Linux arm64 Go coverage, architecture checks and race tests. Exercise Windows named pipes and Unix sockets on their own platforms. No new macOS dependencies, permission prompts or mandatory helper in Direct builds. A skipped platform or fixture is missing evidence.

### Platform evidence matrix

| Execution target | Required evidence before Phase 3 acceptance |
| --- | --- |
| Direct macOS, Linux and Windows desktop runners | Default Go startup, explicit JVM fallback, explicit endpoint, packaged launch, local controls, old database reads and matching CLI contracts. Record actual runner architecture and OS version; a build for another architecture is not a native run. |
| Go macOS, Linux amd64, Linux arm64 and Windows runners | Existing `cored` job, command/render/poll tests, native endpoint behavior and native CLI smoke. Keep the Unix PTY smoke on Unix and Windows API coverage on Windows as declared in CI. |
| JVM compatibility, Linux JDK 17/21/25 | Existing heap/poll/API tests and `jvm-cadence-smoke.sh`. This supplements desktop platform coverage; it does not prove macOS sandbox access. |
| Store macOS | Policy fixtures plus installed signed-app tests below. A Direct run or an unsigned sandbox harness cannot fill this cell. |
| Remote host combinations | Repeat the qualified macOS-client/Linux-core route from [R5 acceptance](ssh-r5-acceptance.md). Linux-client/macOS-core and Windows SSH remain evidence gaps there; do not advertise them as qualified without native receipts. |

Reuse #749's old-client/additive-API, database-upgrade, architecture, race, packaging and real-SSH gates alongside its measurement method. Keep Desktop JVM fallback; retired JVM CLI and `--headless` remain rejected. Preserve unsupported command/format combinations too: `export` currently rejects plain, JSON and CSV with exit 2 and creates no output file. Do not infer that every command supports every renderer format.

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

### Baseline cases to freeze

These are Phase 3 specifications, including gaps in existing assertions, rather than claims that the named suites already cover every row.

| Test seam | Fixed cases and oracle |
| --- | --- |
| `DesktopLaunchOptionsTest`, `GoCoreBootstrapTest`, `GoCoreWiringTest` | Default prefers Go; a missing binary in PreferGo preserves the JVM fallback; `--jvm-collector` skips Go; an unreachable explicit endpoint fails rather than selecting another collector. Check source selection, banner, retention and sample-writer ownership for each mode. |
| `command/command_test.go`, `classification_filter_test.go`, `observe_test.go` | Record help and every accepted flag/default at the baseline SHA, including flags before/after the command, `--json`, `--format`, `--no-color`, `--details`, `--socket`, `--no-autostart`, `--host`, filters, limits and watch thresholds. Preserve child arguments after `observe --`; record errors for missing values, invalid formats, negative bounds and host/socket conflicts. |
| `render/render_test.go`, `channel_privacy_test.go`, `command/lifecycle_format_test.go` | Fixed responses contain a JVM with measured zero heap, a JVM with nonzero heap/GC, a native process with absent JVM fields, and empty results. Keep text labels/units, CSV column order and escaping, JSON types/null/omission and one complete JSONL value per line. Include commas, quotes, newlines and a redaction sentinel. Preserve unknown exit status separately from exit code zero. |
| Command runner and CLI binary against disposable IPC | Capture stdout, stderr and status independently for success (0), unreachable explicit socket with autostart disabled (1), usage/unsupported format (2), and RSS watch threshold at equality (3). Run below/equal/above threshold inputs. Use a PTY for interactive `top`, and fixed locale, width, timezone and color for text receipts. |
| `SshAliasTest`, `command/remote_client_test.go`, `remote` tests | Resolve a synthetic OpenSSH alias including a config Include and an alias distinct from its hostname. Preserve argv boundaries and existing strict verification; reject injection and host/socket ambiguity before dialing. Compare local and remote read-only projections from fixed data, then repeat against the qualified real host. No real user SSH configuration or credentials in fixtures. |
| `tui/terminate_test.go`, desktop control and relaunch entry points | Terminate only a disposable local process with the matching incarnation. Refuse reused PID, self, invalid target and remote mutation before signals; keep denied Store actions denied. Preserve observe's existing child-exit and observer-failure mappings. Test relaunch with a fake launcher before a packaged Direct smoke; never signal unrelated host workloads. |

For each command/format case retain the argv, sanitized IPC input, expected status and separate expected streams. Review the baseline expectations before running the candidate; normalize only the volatile fields declared in that case. Keep renderer/parser tests separate from actual binary receipts so a serialization match cannot conceal collection loss.

## Workloads and expected observations

1. Gradle daemon, isolated TestKit home, Kotlin daemon and workers. Test concurrent builds, approved logs, absent files and relaunch. Replay the [GC fixtures](../verification/902-phase-2-contract-checks.md) on jcmd plus jstat and jstat alone. Expect normalized young 8, full 2 and concurrent 3. Total remains unavailable. A null-to-null comparison cannot count as success.
2. Amper launcher with short-lived JVM children. Identify each process separately. Reject recycled PID observations. Record missed lifetimes separately from missing metrics for observed processes.
3. Mixed Bazel server, JVM workers, native workers and tests. Resolve the embedded JDK for the server with spaces in its path. Native workers retain OS metrics and incur zero JVM lookups.
4. Native Xcode build service and compiler on a Mac. Verify CPU and RSS against controlled inputs, including measured zero. JVM metrics are unsupported. No JVM onboarding or probe is triggered.
5. For G1 on JDK 17, 21 and 25, compare time-aligned used heap against in-process MXBean. Per workload and JDK record eligible observations, available pairs, missing reasons and errors. Proposed accuracy threshold from [the heap spike](908-consolidation-decision.md#phase-3-evidence-and-gates) is at least 95% of paired observations within the larger of 2 MiB or 5% of reference. Report discovery coverage, metric availability and paired-reference coverage separately as defined below. Require all deterministic supported cases, zero false attribution and no Direct coverage loss on matched fixtures. Report absent or disabled counters explicitly. No pairs means inconclusive. Agree a real-world Store coverage minimum in #908 before accepting parity.

### Fixture specification

Each fixture manifest must pin workload/toolchain versions, platform, argv, process parentage and incarnation, expected discovery window, cadence, source timestamps, grants and expected values with units. Store sanitized synthetic inputs in the eventual test changes; keep live captures as separate evidence. Run every applicable workload through Direct and Store policy, and project accepted samples through core-ipc, Live/details, CLI and reopened History. A JVM metric family on a native process is unsupported, not a failed JVM measurement.

| Fixture | Controlled input and required assertions |
| --- | --- |
| Gradle | Ordinary daemon plus a separate `GRADLE_USER_HOME` for TestKit, concurrent worker and test processes. Pin build start/finish and process start times; verify each discovered incarnation and log association. Include readable, absent and revoked logs independently of heap availability. |
| Kotlin | Distinct Kotlin daemon, compiler worker and Gradle parent; retain separate identities during simultaneous compilation. Supply available, stale and missing heap/GC samples, and prove the parent or another compiler cannot supply the child's value. |
| Amper | Launcher and short-lived JVM child with recorded birth/exit times. Include a child living across two ticks and one shorter than a tick; count discovery misses separately instead of dropping them from the report. |
| Mixed Bazel | Reuse `bazel_probe_test.go`: server install path with spaces, JavaBuilder/KotlinCompile/Turbine workers, JVM test, native Swift/Go/Rust workers and native test wrapper containing misleading Java words. Direct JVM rows get eligible probes; Store denies external JVM probes while retaining OS values. Native rows retain CPU/RSS and have zero JVM lookups, diagnostics or probe timeouts. Separate the deterministic argv parser from live OS discovery. |
| Native Xcode | Build service plus compiler ancestry with known start times and a misleading Java token in native argv. Preserve native classification, CPU/RSS (including measured zero), builds and available logs without heap, GC, metaspace, JVM prompt or external JVM tool execution. Run the actual workload on macOS only. |
| JVM numeric reference | G1 JDK 17/21/25, each with known nonzero allocation and a deterministic measured-zero serialization input. Replay both jcmd+jstat and jstat-only GC fixtures from the contract checks. Include missing/disabled counters and late/stale values; never derive heap used from RSS or configured limits. Other collectors need their own reference and acceptance. |

Report discovery coverage as observed expected incarnations / all expected incarnations. Report metric availability as valid fresh observations / eligible observed-process ticks per family, and paired-reference coverage separately as valid aligned pairs / eligible ticks. Missing files, permission failures and timeouts stay in the applicable denominator with reasons; unsupported native JVM families are reported separately. Accuracy uses only aligned pairs, with the alignment tolerance fixed before collection. A measured zero is an available value in these counts; missing, stale, unsupported and denied values cannot become zero. Neither high accuracy on a small visible subset nor matching nulls establishes parity.

Execute all #904 negative specifications, including executor policy overriding a Direct client claim, denied probes before lookup/spawn, no hidden autostart for absent counters, revoked grants with late replies, folder replacement, remote mutation, and authenticated local HTTP allowed independently of stdio MCP denial. Assert both safe results and zero forbidden side effects. Keep prior history and OS zero samples intact. Grant-backed observations are proposed providers, so these are implementation acceptance cases, not evidence of current support.

## Isolate the existing Bazel failure

The [Phase 1 audit](../verification/902-phase-1-architecture-audit.md) observed empty JDK paths on both revisions. Repeat on each host with the same load and toolchain. From cored run the following.

```bash
# Use a separate evidence directory for each immutable revision and host.
go test -json -count=1 -run '^TestBazelEmbeddedJDKDir$' ./internal/poll > argv.json 2> argv.stderr
argv_status=$?
go test -json -count=20 -run '^TestSnapshotMixedBazelJVMAndNativeProcesses$' ./internal/poll > mixed.json 2> mixed.stderr
mixed_status=$?
go test -json -count=1 ./internal/poll > poll.json 2> poll.stderr
poll_status=$?
printf 'argv=%s\nmixed=%s\npoll=%s\n' "$argv_status" "$mixed_status" "$poll_status" > exit-status.txt
```

Run this capture with Bash errexit disabled so failure cannot suppress later receipts. Use independent directories, the same Go version, load profile and test settings on baseline and candidate; preserve every attempt and skip reason. `-count=20` repeats within a test process; also use fresh invocations to distinguish process-local state from host effects. Compare the deterministic argv fixture through bazelEmbeddedJDKDir with the live path at poll/bazel_probe_test.go:122. The mixed fixture re-executes the Go test binary under Java/native names and injects numeric probe results; it does not run a real Bazel build or JVM attach.

If it fails, instrument launch readiness, PID lifetime, process lookup, argv read, classification and timeout separately in a disposable diagnostic patch to poll/bazel_jdk.go and the helper. Record sanitized stage outcomes and elapsed times, then reproduce without instrumentation to check timing effects. Do not weaken assertions, extend timeouts or refresh expected values as the triage fix.

| Result | Disposition |
| --- | --- |
| Same empty-server-JDK assertion on both revisions, deterministic parser passes | Classify as the known baseline signature, with run counts and stage evidence. The cause still needs a defect and owner; candidate parity remains unproven. |
| Deterministic parser fails, new assertion/stage fails, or candidate failure rate rises | Treat as a possible new regression and block acceptance pending attribution. Compare each failure signature, not only the final package status. |
| Both runs green | Retain all trials. This establishes no intermittent-failure fix and cannot replace collector/CLI/platform gates. |

Predeclare trial count and load conditions before comparison. A small equal-rate sample cannot prove equal reliability. Carry an unresolved baseline failure explicitly into #902/#908; any exception needs a named owner and reviewed rationale, never a blanket retry pass or silent exclusion.

## Release evidence and rollback

Reuse [#749](https://github.com/cdsap/daemonitor/issues/749) and [1.5.0 measurements](../verification/1.5.0/README.md) for matched workload and SSH overhead methodology. Repeat baseline and candidate with the same sampling windows, recording CPU, RSS, query latency and network bytes. Report median and tail changes and noise across repeated runs. Escalate unexplained increases for review before rollout. Keep diagnostic classifications and false positives visible.

Require a signed installed TestFlight run for sandbox claims. Record clean install without companion, update, app restart, grant restore, replaced folder, revocation, missing counters, host switches and disconnection. Keep sanitized results, schema diffs and artifact hashes by SHA. Phase 2 authorizes no upload.

The Phase 3 evidence bundle must map each gate to baseline/candidate SHA and artifact digest, host/OS/architecture/toolchains, fixture manifest, exact commands, raw sanitized outputs and exit status, expected/actual observations, skips and an owner for every gap. Include terminal CI job results (not a green aggregate alone), old-reader/additive-IPC and database upgrade/backward-read receipts, real SSH alias/identity evidence, workload coverage and accuracy denominators, matched overhead results and the separate Bazel triage record. Retain installed-app version, signing/entitlement verification and consent lifecycle results without bookmark bytes, protected content or credentials. A missing receipt is incomplete evidence, not a pass.

Stop promotion for any contract failure, credential exposure, forbidden action, host contamination, corrupt history or missing required evidence. Revert the affected provider or transport to the previous verified implementation. Keep Store restrictions active. Verify backward reads on a database copy before binary rollback. If incompatible, stop writes and test recovery on a copy before restoring service. Rerun affected gates and attach evidence to #908.

Also stop for any Direct fallback/control loss, previously available required metrics becoming missing, duplicate durable samples, accepted stale/reused-PID values, or unexplained overhead beyond the agreed budget. Disable a faulty Store provider while preserving independent OS monitoring; do not route through a prohibited Direct tool as recovery. Record the trigger, last verified artifact and database recovery receipt before resuming promotion.

## Open questions for #902

- Who owns each platform, installed sandbox and Bazel triage receipt, and where will the immutable evidence bundle be retained?
- Which native architectures and SSH client/host pairs are release-supported beyond the current CI/evidence matrix? Cross-compilation alone cannot answer this.
- What sampling duration, warm-up, reference alignment tolerance and minimum eligible ticks/pairs apply per workload/JDK? How are short-lived discovery misses budgeted?
- Does review accept #908's proposed 95% Store availability target per supported workload, and what additional per-family thresholds are required? Missing files must remain counted.
- What measured CPU, RSS, query latency and network regression budgets should block rollout? Reuse #749's method without inventing limits from one host's results.
- What attributable result or reviewed exception can clear the known mixed Bazel gate, and who owns that decision? Until then a green comparison cannot establish parity.

Resolve these in #902/#908 before Phase 3 acceptance. This proposal adds no production implementation, CI waiver, release approval or upload authorization.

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
