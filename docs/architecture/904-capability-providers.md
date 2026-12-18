# Capability providers and sandbox enforcement

Phase 2 proposal for [#904](https://github.com/cdsap/daemonitor/issues/904) under #902. Baseline c92e5447, prototype e247276. This specifies design and tests. No permission, binary or default changes are implied.

## Decision

Share the meaning of capabilities across clients. Each executable owns its own enforcement. A client can request less access, never more. Keep process discovery, sample identity, metric semantics and persistence outside providers. Select a provider per operation and target, independent of build-system labels.

## Current behavior

The Direct CLI column describes local commands unless explicitly remote. The Store column describes the bundled desktop and collector. Build 9 also accepts an optional feed from a separately running Direct CLI. Its capabilities belong to that process.

| Operation | Direct desktop | Direct CLI | Store |
| --- | --- | --- | --- |
| Discovery, CPU and RSS | Go by default, JVM fallback supported | Local core or remote read-only snapshot | Bundled core, subject to OS visibility |
| JVM diagnostics | Eligible JVMs via tools or fallback collector | Collector probes where supported | External probes blocked. Paired JVM overlay in build 9 is live only |
| Gradle logs | Configured or discovered locations | Collector-owned reads | Desktop owns read-only folder grant. Saved history survives disconnect |
| SSH | Connections via OpenSSH | OpenSSH alias and read-only bridge | Built-in SSH blocked. Build 9 can display companion rows in Settings |
| Process termination and local commands | Direct policy permits supported actions | Local restrictions still apply, remote bridge read-only | Blocked |
| MCP | Desktop local HTTP and stdio entry points | No new CLI transport | Local HTTP permitted by policy, stdio blocked |
| Relaunch and updates | Relaunch permitted, updater follows channel | Collector autostart follows local options | No background relaunch or external autostart. Signed bundled core is part of desktop startup |

| Workload | Shared eligibility rule | Store handling |
| --- | --- | --- |
| Gradle daemon, wrapper, worker | Evaluate each process by detected runtime | Independent grants for daemon logs and proposed JVM counters. A readable folder can lack a specific PID log |
| Kotlin daemon | JVM metrics when identity and provider support are established | No Gradle log prerequisite |
| Amper | Classify each launcher and child separately | Keep visible OS fields even with no JVM provider |
| Bazel | Distinguish JVM server, JVM workers and native actions or tests | Never infer JVM from a Java-looking argument. No external JDK tool lookup |
| Xcode | Native build services and compilers have no JVM heap | Preserve CPU and RSS. Evaluate any observed JVM separately |

## Proposed provider contract

A capability is an operation plus a provider, such as JVM read via tools or JVM read via selected counters. A denial for tools cannot disable an independently allowed read path. No fallback may bypass an explicit denial of the underlying operation.

| Stage | Input and owner | Result |
| --- | --- | --- |
| Eligibility | Executor checks embedded channel, operation, target locality, runtime and platform before any I/O | Allowed candidate or terminal reason. Unknown channels fail closed for privileged actions |
| Authorization | Grant owner validates scope, target and generation. No prompt on background refresh | Authorized lease or actionable reason. The UI requests access only after explicit user interaction |
| Execution | Provider rechecks policy and lease at use time, binds to host_id, pid, start_time_ms and producer epoch core_instance_id | Typed fields, source timestamps, provider identifier, grant generation and safe reason codes |
| Publication | Canonical sample owner from #905 rechecks identity, lease generation and freshness | One accepted update per family and measurement. Drop late replies after revoke, host switch, PID reuse or core restart |

Use [#903 field states](903-metric-contract.md). **available** includes measured zero. **unsupported** means structurally inapplicable, for example native heap. **blocked_by_policy** means the build or target prohibits the operation. **permission_required** means a grant is needed. **permission_denied** means access was explicitly refused or revoked. **missing** means an authorized source lacks the file or counter. **failed** covers transient probe or decoding errors. **stale** marks expired data. **unknown** covers insufficient evidence, including older producers. Partial families carry per-field states. Never synthesize a numeric zero for unavailable data.

Describe eligibility without reading protected files. Check policy before disclosing grant or target details. Retain candidate failures for diagnosis. If a permitted provider succeeds, report its source. Otherwise show the most relevant permitted provider's actionable state. Keep user-selected capabilities independently revocable. Cancel pending work, invalidate live values from that source, close handles and remove its stored grant on disconnect. Retained history follows existing retention rules. A failed restore requires a new selection when access cannot be re-established.

## Enforce at the side effect

Paths are relative to the repository. Kotlin names identify production files by basename.

- Desktop. CapabilityPolicy.kt lines 7–15, DesktopLaunchOptions.kt lines 23–54 and WatcherService.kt gate startup, host changes and UI. Preserve explicit sockets and JVM fallback on Direct. Store rejects both override paths. Replace the SettingsScreen.kt line 250 Gradle model check for pairing with operation-specific visibility.
- Collector. Keep cored/internal/distribution/policy.go authoritative for Go. Check poll/jvm_schedule.go before scheduling, heap/probe.go and heap/flags.go before lookup or execution, tui/terminate.go before signaling, command/observe.go before running a workload and bootstrap/start_unix.go or start_windows.go before spawning.
- Network. Keep remote/dial.go and cored/cmd/daemonitor-cored/main.go runRemoteBridge checks independent. The bridge must reject mutations even for an authorized client. A future Store transport needs its own permission distinct from invoking OpenSSH. Reuse #906 host pinning and read-only sessions.
- Local integrations. DaemonitorMcpHttpServer.kt checks localMcpHttp. DaemonitorMcpStdio.kt checks mcp. RelaunchCommand.kt checks backgroundRelaunch and externalCommands. Maintain these independent gates.
- Prototype boundary. cored/internal/command/share_heap.go lines 134 and 227–228 introduce a macOS mismatch fallback with a custom child launcher. It does not directly call distribution.Restricted. Keep this command Direct-only and require an explicit guard before dialing or spawning if retained. This is a defense-in-depth gap in prototype code. It does not demonstrate that the shipped Store app can launch this CLI.

## Options for Phase 3

| Option | Advantage | Failure or cost | Recommendation |
| --- | --- | --- | --- |
| Host-owned security-scoped bookmarks | Reuses StoreLogs.kt and packaging/macos/GradleLogAccess.m | Revocation, stale bookmarks, directory replacement and absent files | Separate read-only grants for daemon logs and the specific perfdata folder. No parent folder grant |
| Native HotSpot counters | Single installation for supported JVMs | Disabled or unlinked files, GC layout variation, sensitive arguments | Validate numeric allowlist, bounds, owner, symlinks and incarnation. Compare coverage separately from accuracy |
| Bundled sandboxed XPC parser | Isolates untrusted parsing | Adds lifecycle and packaging work. No automatic access to another process's grants | Consider only after measuring isolation needs. Pass only bounded bytes |
| Embedded SSH | Avoids local external commands | Requires outbound entitlement, host verification and credential design | Evaluate under #906 while preserving Direct aliases |
| Optional Direct companion | Can fill some access gaps | Additional install, pairing, version mismatch and second-writer risk | Experimental only. Require explicit opt-in, authenticated sessions and narrow fields. Never start silently on denied access |

Keep keys, tokens, raw perfdata, private paths and command lines out of capability responses and diagnostics. Use stable reason codes. See [Apple file access](https://developer.apple.com/documentation/security/accessing-files-from-the-macos-app-sandbox) and [the Phase 1 audit](../verification/902-phase-1-architecture-audit.md).

## Negative test specifications for #907

Extend CapabilityPolicyTest.kt, cored/internal/distribution/policy_test.go and poll/store_policy_test.go. Use fake runners, sockets, signal handlers and file openers. Assert zero forbidden calls as well as the result.

1. Force Direct flags, a custom socket and JVM fallback against a Store build. Bypass the UI to request probes, flag reads, termination, observation, external autostart, SSH dial and bridge startup. Every prohibited entry point must fail before side effects. Include the prototype mismatch launcher if retained.
2. Request remote mutations from Direct and Store. Deny before execution. Verify the Direct read-only path still works. Reject changed host keys and producer identity changes.
3. Verify Store builds hide Connections and MCP and reject stdio MCP, local HTTP MCP and background relaunch even with saved preferences. Verify authenticated loopback HTTP on Direct builds, including rejection of unauthenticated requests.
4. Exercise missing, refused, restored and revoked grants. Disconnect during a read and deliver a late sample. Assert no resurrection, no new reads, no raw content in diagnostics and no removal of previously retained history. A Gradle grant cannot authorize perfdata.
5. Mix Gradle, Kotlin, Amper, JVM and native Bazel workers and native Xcode. Deny JVM probes and preserve measured OS values including zero. Replace a PID and confirm the old sample cannot attach. Missing perfdata must never trigger hidden CLI startup.
6. Compare Direct defaults on macOS, Linux and Windows against the baseline, including help, output schemas, explicit sockets, supported control actions and SSH aliases. No macOS bridge or grant dependency may enter other platform builds.

## Open decisions

Phase 3 must measure whether grant-backed counters cover real workloads and whether embedded SSH can support the required credentials. #905 must determine the authorized ingestion point and writer for each mode. #908 should decide whether any remaining gap warrants an optional companion, a narrower Store release or deferral. Preserve current Direct behavior pending that decision.

See [cross-contract checks and baseline evidence](../verification/902-phase-2-contract-checks.md).
