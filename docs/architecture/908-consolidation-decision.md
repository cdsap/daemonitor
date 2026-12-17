# ADR 908 · Share one monitoring model across Direct, Store and CLI

**Proposed for review** under [#902](https://github.com/cdsap/daemonitor/issues/902) and [#908](https://github.com/cdsap/daemonitor/issues/908). This decision authorizes no release or migration.

## Recommendation

Preserve Direct desktop and CLI behavior and prioritize signed and notarized Direct distribution while Store evidence is incomplete. Share one Go collector implementation and one desktop UI, with each host having one sample owner and replaceable providers for operations that depend on OS permissions. Keep the companion experimental and out of the required installation path. This is a research recommendation, not authorization to change distribution or signing.

**The Store cannot currently claim the required live heap coverage without another installation.** A single-install numeric counter reader is feasible for some G1 JVMs, but absent or disabled files have no value to read. The retained proof below demonstrates this gap independently of accuracy. No permitted replacement provider has been demonstrated for those cases. This does not prove all single-install approaches impossible; it means the current evidence fails the requirement. Do not count RSS, heap limits or log snapshots as live heap.

Do not resume Store releases on the strength of build 9 or this spike. Offer an OS-metrics-first Store scope, with explicitly optional JVM metrics and currently unavailable SSH, for product approval only if that narrower product is wanted. A companion is unnecessary for that scope. For broader JVM coverage today, recommend Direct; an optional companion can supplement a Store app but cannot be made mandatory by this decision. Keep #902 open for the missing empirical gates.

## Why the current paths disagree

The [audit](../verification/902-phase-1-architecture-audit.md) compares main c92e5447 with a local build 9 experiment, e247276. Prototype identifiers and line references describe that historical checkout. Its source is absent from the current checkout. The [contract checks](../verification/902-phase-2-contract-checks.md) record the earlier GC discrepancy and its test inputs. The [current evidence ledger](../verification/902-consolidation-evidence.md) traces source at 9fdb71f, provides retained proof commands and separates rerun results from historical claims and untested requirements.

```text
Current Direct default
  Go poll → snapshot → persistence attempt → desktop Live and CLI
                    → committed records → History
Current Store checkout (9fdb71f)
  bundled poll → snapshot → Store persistence attempt → desktop Live
                          → committed samples → History
  desktop granted Gradle logs → build aggregation → retained builds
Historical build 9 prototype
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

| Option | Coverage and setup friction | Security and App Review risk | Maintenance and rollback |
| --- | --- | --- | --- |
| Self-contained Store | One Mac install plus independent read-only grants. OS metrics where permitted; missing counters and remote authentication remain gaps | Small grant scope, no external tool execution. Validate entitlements, numeric input and bundled libraries on installed app; eligibility is unproven | Shared model, grant and transport adapters. Disable an unqualified provider, retain OS metrics; pause releases if required coverage fails |
| Optional companion | Extra install, Terminal, repeated pairing and lifecycle. Can supplement JVMs; build 9 lacks full remote queries | Unsandboxed executor and authenticated ingress enlarge trust boundary. Dependency on outside functionality needs review; no approval assumed | Second protocol, version compatibility and support burden. Revoke session and stop ingestion without altering the Store baseline |
| Direct only | One signed/notarized Mac install; retains probes, SSH aliases and existing limitations | Broader OS/tool access; no Store review. Signing and notarization still require independent verification | Fewest new providers, no Store reach. Keep last verified binary and test database backward reads before rollback |

Every SSH option assumes a compatible collector already running on the target. Bundling an XPC parser could isolate untrusted input, but cannot supply a missing file grant. Do not introduce XPC solely to increase access.

## Phase 3 evidence and gates

Earlier notes reported ad hoc Temurin 17/21/25 comparisons, sandbox denials, JDK 21 bookmark restores and a loopback SSH handshake. Their harnesses and raw results are absent from this checkout; treat them as historical reports, not reproduced acceptance evidence. The retained [disposable proof](../../scripts/spikes/store-heap/README.md) rerun on Zulu 17 and 21 matched six of six G1 file/MXBean pairs, and found no counter file with perfdata disabled on either JDK. JDK 25, live Direct attach comparison and installed sandbox/bookmark checks remain outstanding. Neither fixture accuracy nor a loopback handshake establishes end-to-end support. See the [evidence ledger](../verification/902-consolidation-evidence.md).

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

## Scoped follow-ups and ownership

These existing issues hold the bounded work; no issue creation or state change is implied.

- [#903](https://github.com/cdsap/daemonitor/issues/903): Go model/heap and core-ipc owners freeze units, family freshness, incarnation and legacy projections before adding providers.
- [#904](https://github.com/cdsap/daemonitor/issues/904): macOS and distribution owners validate grants, counter layouts and collector-side enforcement, including late reads after revocation. Complete JDK 25 and installed coverage evidence before claiming single-install heap.
- [#905](https://github.com/cdsap/daemonitor/issues/905): monitoring/storage owners prototype authorized ingestion before one writer; compare Live, details, History and CLI on the same scope and tick, then test rollback on database copies.
- [#906](https://github.com/cdsap/daemonitor/issues/906): remote owners qualify embedded SSH against Connections and the existing read-only bridge with host-key, reconnect, version and host/PID isolation tests. Keep Direct OpenSSH unchanged.
- [#907](https://github.com/cdsap/daemonitor/issues/907): desktop/CLI owners freeze outputs and controls across platforms, run real Xcode builds and installed Store checks, and attribute the existing Bazel flake separately.
- [#908](https://github.com/cdsap/daemonitor/issues/908): distribution/product owners review this recommendation and either keep Store paused or approve a narrower feature set. Migration and releases need separate authorization after evidence passes.
