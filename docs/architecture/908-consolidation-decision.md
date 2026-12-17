# ADR 908 · Share one monitoring model across Direct, Store and CLI

**Proposed for review** under [#902](https://github.com/cdsap/daemonitor/issues/902) and [#908](https://github.com/cdsap/daemonitor/issues/908). This decision authorizes no release or migration.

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

## Migration order if approved

| Stage and owner | Disposition | Compatibility check and rollback |
| --- | --- | --- |
| 1 · Go heap, model and core-ipc | Retain shared parser corrections and explicit GC fields as separately reviewed patches. Keep legacy aliases | Compare both probe paths, old readers and CLI fixtures. Revert parser patches independently |
| 2 · Monitoring and storage | Migrate selection from StoreHeapSource to the snapshot owner. Remove the desktop overlay after parity | Shadow-compare without a second writer. Stop new ingestion before restoring the old owner |
| 3 · macOS host and distribution policy | Validate scoped numeric input. Retain the shared_metrics allowlist principle. Retire the duplicate wire model if the companion is unnecessary | Test revocation and late replies. Disable the provider on failure and keep OS monitoring |
| 4 · Remote adapters and desktop | Migrate qualified SSH reads to the host selector. Remove the Settings SSH list after parity | Keep Direct OpenSSH unchanged. Disable the Store transport if validation fails |
| 5 · Packaging and settings | Remove the temporary collector launcher and manual pairing UI from the proposed Store path. Archive the experiments separately | Require fresh install and relaunch without a companion. If coverage fails, pause Store rollout and reassess scope |

## Remaining decisions

Can the signed host pass scoped observations privately to its bundled collector? Which GC layouts and SSH authentication methods qualify? Can older readers tolerate metadata changes? What real-workload coverage and overhead should block release? Record the evidence and any exceptions in #902 before scheduling production work.
