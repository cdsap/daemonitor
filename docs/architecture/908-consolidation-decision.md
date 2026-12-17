# ADR 908 · Share one monitoring model across Direct, Store and CLI

**Status: proposed for review · 17 December 2026.** Architecture notes for [#902](https://github.com/cdsap/daemonitor/issues/902) and [#908](https://github.com/cdsap/daemonitor/issues/908). Phase 2 records design and test specifications only. This decision authorizes no production change, release or migration.

## Recommendation

Preserve Direct desktop and CLI behavior. Validate a self-contained Mac App Store edition first. Give each host one sample owner, with replaceable providers for operations that depend on OS permissions. Keep the companion experimental and out of the required installation path.

**Live heap coverage remains unresolved.** Hold public Store submission. If ordinary supported Gradle or JVM Bazel workloads need an external tool to report used heap reliably, keep Direct as the primary channel and return the scope decision to product review. Do not count RSS, heap limits or log snapshots as live heap.

## Why the current paths disagree

The [audit](../verification/902-phase-1-architecture-audit.md) compares main c92e5447 with a local build 9 experiment, e247276. Prototype identifiers and line references describe that local checkout. Its source is outside this PR. The [contract checks](../verification/902-phase-2-contract-checks.md) record the observed GC discrepancy and its test inputs.

```text
Current Direct default
  Go poll → snapshot → persistence attempt → desktop Live and CLI
                    → committed records → History
Current Store prototype
  bundled poll → snapshot → Store persistence attempt → desktop + paired heap → Live
                          → committed records without paired heap → History
  companion SSH → separate Settings list

Proposed for each monitored host
  authorized observations → identity and freshness checks → canonical snapshot
      ├─ publication with persistence status → Live, details, authorized CLI
      └─ one writer per scope → committed samples → History
  selected remote host → pinned read-only session → same views, remote storage
```

Publication remains possible after a failed write. Show the persistence failure and last confirmed commit. Never backfill a missing measurement using a later Live value. A CLI on a different core or storage scope need not see the same rows.

## Capability matrix

| Operation | Direct desktop and CLI baseline | Store target | Degraded behavior |
| --- | --- | --- | --- |
| Discovery, CPU, RSS | Existing Go collector, desktop fallback preserved | Bundled collector subject to OS visibility | Missing fields retain explicit reasons |
| JVM memory and GC | Keep current probes and CLI semantics | Evaluate user-authorized HotSpot counters per family | Native processes remain visible without JVM prompts. Missing files remain missing |
| Logs and builds | Existing discovery and retention | Scoped host reads for selected Gradle logs | Disconnect stops new reads. Retain history under existing rules |
| SSH | Preserve OpenSSH aliases and remote bridge | Evaluate an embedded client against the same bridge | Refuse unsupported profiles and identity changes. No silent downgrade |
| MCP and control | Preserve current per-command policy | Keep local HTTP separate from blocked stdio. Keep termination, external tools and background relaunch restricted | Enforce restrictions before side effects |

See [metric semantics](903-metric-contract.md), [provider policy](904-capability-providers.md), [ownership](905-snapshot-persistence.md), [SSH sessions](906-ssh-sessions.md) and [regression gates](907-regression-gates.md).

## Consolidated contracts

These contracts apply together to every candidate. A transport or provider replacement cannot relax another contract.

| Contract | Required boundary in the proposed flow |
| --- | --- |
| #903 · metrics | Bind observations to host, PID, start time and producer epoch. Select per family before publication; retain acquisition times, units, measured zero and explicit unavailable states. Never require heap success for GC, infer heap from RSS or infer event totals from GC durations. |
| #904 · capabilities | Each executor checks its embedded policy before I/O, then runtime support and operation-specific grants. A Gradle log grant cannot authorize counters or SSH. Revocation invalidates in-flight observations by grant generation; a companion cannot bypass a denial. |
| #905 · persistence | Choose one writer per mode and storage scope. The Store host may send bounded numeric observations through a private authenticated ingestion interface; public and SSH read-only APIs cannot ingest. Freeze selection before Live, CLI and the writer consume it. Commit receipts deduplicate retries by scope, host, epoch and sequence. |
| #906 · remote sessions | Bind the existing host selector and all remote views to one cancellable, pinned read-only session. Use remote source time, reject old selection generations and changed identities, and leave remote retention with the remote writer. |
| #907 · regression | Freeze Direct desktop defaults, JVM fallback, explicit sockets, CLI outputs and platform behavior. Validate independent expected fixture values before consumer parity. Existing passing tests do not establish installed Store coverage or release readiness. |

In JVM fallback mode Kotlin remains the sole local process-sample writer. In Store HostGradleLogs mode the desktop owns granted log aggregation, while the bundled core owns process samples. Remote browsing creates no local process-history mirror. Unknown ownership prevents writes; changing a provider does not transfer database ownership.

## Options considered

| Option | Coverage | Setup | Review exposure | Maintenance |
| --- | --- | --- | --- | --- |
| Self-contained Store | OS metrics available where permitted. Local heap and remote authentication need proof | One Mac install, scoped consent and SSH profile | Validate entitlements, grant use and bundled libraries | Shared model with additional providers |
| Optional companion | Can supplement supported JVMs. Build 9 lacks full remote queries | Additional install, authorization and lifecycle | Review dependency on external functionality | Additional protocol, version compatibility and support burden |
| Direct only | Retains current probes and SSH, including their existing limitations | One Mac install | No Store review. Signing and notarization remain separate work | Fewest new providers, no Store reach |

Every SSH option assumes a compatible collector already running on the target. Bundling an XPC parser could isolate untrusted input, but cannot supply a missing file grant. Do not introduce XPC solely to increase access.

## Phase 3 evidence and gates

Local ad hoc tests on Apple silicon compared three G1 allocations each on Temurin 17, 21 and 25. The unrestricted control matched the in-process used heap in all nine samples. The sandbox denied all nine ungranted reads. An earlier JDK 21 fixture succeeded after selecting its folder and on two bookmark restores. Some older JVMs lacked accessible counter files. A loopback SSH fixture completed a pinned handshake after adding outgoing network permission to a test bundle. These narrow tests establish neither installed Store coverage nor remote authentication.

1. **JVM coverage.** Measure regular Gradle, isolated TestKit, JVM Bazel and supported Kotlin and Amper workloads separately. Record eligible ticks, valid pairs and missing reasons per workload, collector and JDK. Proposed release threshold for review is at least 95% available ticks in each supported workload after warm-up and consent, with no consistently invisible supported process. Include missing files in the coverage denominator. Track deliberately disabled counters separately as negative tests. Never silently exclude failures.
2. **Accuracy.** Independently require at least 95% of time-aligned G1 pairs on each JDK within the larger of 2 MiB or 5% of MXBean used heap. Zero pairs is inconclusive. Validate counts against known nonzero and zero fixtures. Validate other collectors separately. Require zero wrong-host or reused-PID joins.
3. **Durability.** Replay the #905 timeline. Require exactly one durable row per accepted incarnation and committed tick, zero duplicate inserts, and explicit gaps after failed writes. Reopen old and migrated copies. Verify retention and rollback before changing schema.
4. **Transport and policy.** Require every #904 denial and #906 session scenario to pass, including changed keys, stale grants, clock skew and disconnect. Verify on an installed signed build before claiming sandbox parity. Require zero forbidden side effects or credential disclosures.
5. **Compatibility.** Apply #907 across supported platforms. Require zero unexplained output changes or Direct coverage losses. Keep the intermittent mixed Bazel failure visible until attributed. Collect matched overhead measurements before choosing rollout limits.

The coverage target is a proposal, not a measured result or an approved relaxation of the product requirement. Agree on sampling duration, warm-up and missed short-lived processes before collecting acceptance data.

For each gate, attach baseline and candidate SHAs, binary hashes, exact commands, platform/JDK/collector, consent state, raw counts and sanitized failures to the #902 evidence record. Report coverage and accuracy separately for each workload/JDK/collector cell; do not pool successes across cells. Record missed process lifetimes separately from eligible ticks. A skipped required cell, zero valid pairs or an unagreed performance budget leaves the gate unresolved. The narrow experiments above are historical reports, not measurements performed by this ADR or proof that these gates pass.

Monitoring and distribution owners must agree numeric CPU, RSS, queue-drop, storage-growth and warm p50/p95 latency regression budgets before Phase 3 comparison runs, using #907's matched-workload method. Record observed baseline, candidate, delta and budget for each. Until budgets and results exist, overhead is unresolved rather than implicitly acceptable.

## Migration order if approved

All dispositions below are proposed end states, conditional on Phase 3 evidence. Keep experiments available for comparison until their replacement qualifies. This order is a plan for later scoped implementation tasks, not permission to remove prototype code now.

| Stage, module and responsible owner | Component and disposition | Compatibility check and rollback |
| --- | --- | --- |
| 1 · cored heap/model, core-ipc · metric and parser maintainers | **Retain** shared parser changes with independently verified semantics, including G1 capacity wording and explicit GC fields. Keep legacy aliases | Compare jcmd plus jstat and jstat-only nonzero/zero fixtures, old readers and CLI goldens. Review intended corrections separately from compatibility projections. Revert parser patches independently without changing providers |
| 2 · cored monitoring/store, core monitoring modes · snapshot and storage maintainers | **Migrate** StoreHeapSource selection into the canonical snapshot owner, then remove the desktop overlay | Shadow-compare full identity, freshness and per-family values without a second writer. Replay #905 retries, failed writes and reopen/retention cases. Disable ingestion, stop the new writer and verify a database copy before restoring the previous sole owner; never run both writers |
| 3 · macOS host bridge, cored ingestion/distribution · sandbox and provider maintainers | **Migrate** shared_metrics numeric allowlist and bounded authenticated transport into provider ingestion. Retire its duplicate wire model and heap-dependent filtering; retain no required companion path | Test missing heap with valid GC, revoked grants, forged identity, replay and frame bounds. Keep legacy CLI serialization unchanged through adapters. Disable the new provider on failure, clear its live candidates and preserve OS sampling and retained rows |
| 4 · core-ipc remote adapters, desktop host views · remote-session maintainers | **Migrate** the SSH list into Connections and the normal host selector; remove the separate Settings list after parity | Require same-session Live, diagnostics and History or explicit unavailable endpoints, plus host-switch/cancellation tests. Keep Direct OpenSSH unchanged. Disable Store transport on failure; retain local monitoring rather than restoring an unbound remote list |
| 5 · cored command/share_heap and packaging · CLI and distribution maintainers | **Remove** the temporary collector and version-mismatch launcher from the proposed Store path | Test clean install, missing/mismatched collector and restart with no hidden spawn, private database or fallback install. Preserve existing Direct commands pending separate compatibility review. On failure disable the candidate provider and pause Store rollout; do not restore a hidden launcher |
| 6 · desktop settings and macOS distribution · settings and distribution maintainers | **Remove** the manual pairing UI from the self-contained Store path after counter and SSH decisions | Verify onboarding and recovery without companion, including no Gradle grant and native workloads. If an optional companion is later approved, **migrate** pairing into operation-specific access settings with authenticated, revocable sessions. Revert that optional UI/provider together; missing data cannot trigger installation or pairing |

Before each stage, record the previous verified binary/configuration and database schema versions. Additive metadata still requires old Kotlin and Go reader checks on disposable copies. If a previous binary cannot read the candidate schema, stop writes and validate recovery on a copy before rollback. Never destructively downgrade the active database. Each stage reruns its affected #907 gates; a later stage cannot waive an earlier failure.

## Remaining decisions

| Open assumption | Responsible role and required evidence | Blocking consequence |
| --- | --- | --- |
| Selected counters satisfy the live heap requirement | Metric and distribution owners: installed signed-app coverage and independent accuracy by workload/JDK/collector, including absent files and short-lived JVMs | **Unresolved until measured.** Failed coverage returns the Store scope to product review: narrower scope, optional companion or Direct-only. No automatic companion adoption |
| The host can privately supply scoped numeric observations to its bundled collector | Sandbox and snapshot owners: authenticated, bounded ingestion, grant-generation revocation and no general write endpoint | Keep the provider disabled if the authorized transfer cannot be demonstrated |
| Counter layouts and parser isolation are supportable | Metric and sandbox owners: supported layouts, file-owner/symlink/bounds tests and measured parsing resource cost | Unsupported families stay unavailable. Choose XPC only if isolation evidence justifies its maintenance cost |
| Embedded SSH meets required authentication and identity binding | Remote and distribution owners: credential ownership, minimum remote version, supported profile methods, per-response identity and installed entitlement tests | Store SSH remains unavailable; preserve Direct OpenSSH and never silently downgrade |
| Additive metadata preserves existing readers and recovery | Storage and core-ipc owners: old/new reader matrix, upgrade, retention and rollback on database copies | No new-schema writes until compatibility or an explicit versioned migration is reviewed |
| Coverage and overhead thresholds reflect the intended product | Product, monitoring and distribution owners: agree observation duration, warm-up, workload support and numeric overhead budgets before measurement | Unagreed limits or missing evidence keep validation open; do not lower thresholds after observing failures |

## Approval boundaries

Record Phase 3 proposals, results, unresolved cells and any reviewed exceptions in the #902 architecture evidence, linked back to this ADR and #903–#907. Architecture review selects the option and authorizes separately scoped implementation work only after resolving its required assumptions. No option is recorded here as ready to ship.

Release approval is a separate distribution-owner decision after compatibility, installed signed/TestFlight validation, packaging, entitlement and applicable review requirements have evidence. Passing technical gates or accepting this ADR does not authorize signing, uploading, publishing, submission or a release. If Store validation fails, keep Direct as the comparison and distribution baseline while product review decides the next scope.
