# Capability providers and sandbox enforcement

Phase 2 proposal for [#904](https://github.com/cdsap/daemonitor/issues/904) under [#902](https://github.com/cdsap/daemonitor/issues/902). Baseline c92e5447, prototype e247276. This specifies design and tests. No permission, binary or default changes are implied. Prototype references below describe build 9, not necessarily files present in this checkout.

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

## Proposed workload matrix

Every cell permits discovery and independently readable CPU/RSS, subject to OS visibility. JVM eligibility means a confirmed JVM incarnation and a supported counter layout; it does not promise that metrics are available. CLI here means the existing Direct CLI, not a new distribution channel. An APP_STORE executable remains restricted regardless of which client contacts it. Remote CLI reads retain the remote bridge's read-only contract.

| Workload | Direct desktop | Store desktop and bundled core | CLI |
| --- | --- | --- | --- |
| Gradle | Existing JVM probes and log discovery; OS permissions still apply | Tools blocked; proposed selected counters need their own grant. Daemon logs use a separate read-only bookmark | Existing local collector probes and logs; remote values only from the selected host |
| Kotlin | Existing probes for confirmed JVM daemons | Tools blocked; proposed counters independent of Gradle logs or grants | Existing JVM probes; no Gradle-folder prerequisite |
| Amper | Classify launcher and children; JVM probes only for JVM rows | Native rows retain OS values; eligible JVM rows may use proposed granted counters | Same runtime distinction as Direct desktop |
| Bazel | Existing JVM-server and JVM-worker probing, including supported embedded JDK lookup; native actions remain OS-only | No external tool/JDK lookup; proposed counters only for confirmed JVM rows | Preserve embedded-JDK support for JVMs and OS-only native rows |
| Xcode | Native services and compilers retain OS values; JVM families unsupported | No JVM grant prompt for native rows; any independently detected JVM uses the same proposed counter policy | Native rows stay OS-only; no fabricated heap or GC |

For each cell, evaluate four independent axes: embedded **build policy** (operation allowed or blocked), **runtime support** (supported, unsupported or unknown for platform/runtime/layout), **user grant** (not required, required, active, denied or revoked), and **attempt outcome** (not attempted, available, missing, failed or stale). A grant cannot turn a blocked tool into an allowed tool. An authorized absent perfdata file is missing, not permission denied. A timeout is failed, not unsupported. If policy denies a candidate, stop there and leave later axes unevaluated rather than inspecting protected files.

## Proposed provider contract

A capability is an operation plus a provider, such as JVM read via tools or JVM read via selected counters. A denial for tools cannot disable an independently allowed read path. No fallback may bypass an explicit denial of the underlying operation.

| Stage | Input and owner | Result |
| --- | --- | --- |
| Eligibility | Executor checks embedded channel, operation, target locality, runtime and platform before any I/O | Allowed candidate or terminal reason. Unknown channels fail closed for privileged actions |
| Authorization | Grant owner validates scope, target and generation. No prompt on background refresh | Authorized lease or actionable reason. The UI requests access only after explicit user interaction |
| Execution | Provider rechecks policy and lease at use time, binds to host_id, pid, start_time_ms and producer epoch core_instance_id | Typed fields, source timestamps, provider identifier, grant generation and safe reason codes |
| Publication | Canonical sample owner from #905 rechecks identity, lease generation and freshness | One accepted update per family and measurement. Drop late replies after revoke, host switch, PID reuse or core restart |

The proposed language-neutral result is a design shape, not a new wire schema:

```text
ProviderResult {
  operation, provider_id, executor_id
  target: { host_id, core_instance_id, pid, start_time_ms }
  policy: allowed | blocked
  support: unevaluated | supported | unsupported | unknown
  grant: unevaluated | not_required | required | active | denied | revoked
  grant_generation: optional opaque generation
  attempt: not_attempted | available | missing | failed | stale
  families: { family -> { measured_at_ms, freshness_budget_ms,
                          fields: { field -> { state, optional typed_value_and_unit } } } }
  reason_code: optional bounded identifier
}
```

Only available fields contain values. A blocked or unauthorized result contains no new measurements. Partial success uses per-field states; a top-level available attempt does not imply every family succeeded. Grant generations and executor identities are trusted local/session metadata, not client assertions or transferable authorization. The grant owner keeps the actual bookmark or handle private. Consumers receive only safe identifiers and actionable states; they never receive bookmark bytes or protected paths. Adapters project these outcomes to #903 states while retaining the separate axes for diagnostics. Negotiate any future serialized metadata separately; existing CLI/IPC formats remain unchanged.

Project the first terminal decision in evaluation order: blocked policy becomes blocked_by_policy; unsupported runtime becomes unsupported; unknown support becomes unknown without prompting; required grant becomes permission_required; denied or revoked grant becomes permission_denied. Only supported, authorized candidates execute. Their outcomes map to available, missing, failed or stale per field. A not_attempted candidate has no measurement and needs its eligibility or authorization reason; it cannot imply available or measured zero.

Use [#903 field states](903-metric-contract.md). **available** includes measured zero. **unsupported** means structurally inapplicable, for example native heap. **blocked_by_policy** means the build or target prohibits the operation. **permission_required** means a grant is needed. **permission_denied** means access was explicitly refused or revoked. **missing** means an authorized source lacks the file or counter. **failed** covers transient probe or decoding errors. **stale** marks expired data. **unknown** covers insufficient evidence, including older producers. Partial families carry per-field states. Never synthesize a numeric zero for unavailable data.

Describe eligibility without reading protected files. Check policy before disclosing grant or target details. Retain candidate failures for diagnosis. If a permitted provider succeeds, report its source. Otherwise show the most relevant permitted provider's actionable state. Keep user-selected capabilities independently revocable. Cancel pending work, invalidate live values from that source, close handles and remove its stored grant on disconnect. Retained history follows existing retention rules. A failed restore requires a new selection when access cannot be re-established.

## Enforce at the side effect

Paths are relative to the repository. Kotlin names identify production files by basename.

- Desktop. CapabilityPolicy.kt lines 7–15, DesktopLaunchOptions.kt lines 23–54 and WatcherService.kt gate startup, host changes and UI. Preserve explicit sockets and JVM fallback on Direct. Store rejects both override paths. Replace the SettingsScreen.kt line 250 Gradle model check for pairing with operation-specific visibility.
- Collector. Keep cored/internal/distribution/policy.go authoritative for Go. Check poll/jvm_schedule.go before scheduling, heap/probe.go and heap/flags.go before lookup or execution, tui/terminate.go before signaling, command/observe.go before running a workload and bootstrap/start_unix.go or start_windows.go before spawning.
- Network. Keep remote/dial.go and cored/cmd/daemonitor-cored/main.go runRemoteBridge checks independent. The bridge must reject mutations even for an authorized client. A future Store transport needs its own permission distinct from invoking OpenSSH. Reuse #906 host pinning and read-only sessions.
- Local integrations. DaemonitorMcpHttpServer.kt checks localMcpHttp. DaemonitorMcpStdio.kt checks mcp. RelaunchCommand.kt checks backgroundRelaunch and externalCommands. Maintain these independent gates.
- Prototype boundary. cored/internal/command/share_heap.go lines 134 and 227–228 introduce a macOS mismatch fallback with a custom child launcher. It does not directly call distribution.Restricted. Keep this command Direct-only and require an explicit guard before dialing or spawning if retained. This is a defense-in-depth gap in prototype code. It does not demonstrate that the shipped Store app can launch this CLI.

The authority is the executing binary's embedded metadata, intersected with its supported operations and locally validated grants. Neither a client-supplied channel, saved setting, pairing request nor a remote capability response can widen it. The desktop, Go core, CLI and any future helper must each enforce their own ceiling before lookup, open, spawn, signal or network dial. A Direct client connected to a Store core cannot enable probes or control; a Store client cannot make its own process execute OpenSSH merely because a remote Direct core permits SSH. Bundled Store core startup stays a narrowly defined signed launch path, distinct from arbitrary executable autostart. Unknown-channel fail-closed behavior is a proposed requirement, not a claim about today's Go Restricted function, which checks APP_STORE specifically.

For the macOS bridge, StoreLogs.kt owns the log watcher and packaging/macos/GradleLogAccess.m owns bookmark restoration and security-scope lifetime on the AppKit main queue. GradleDaemonHomeAccess is a readability probe, not an authorization token for counters, SSH or pairing. Do not pass a resolved desktop path to Go and assume it conveys authority. A future counter reader must run in the scope-owning process, or use a separately validated sandbox-supported transfer. A parser helper receives bounded bytes and no ambient folder grant. Availability UI must query the operation-specific result even with no Gradle access model; granting or disconnecting Gradle logs must not change companion visibility.

## Options for Phase 3

| Option | Advantage | Failure or cost | Recommendation |
| --- | --- | --- | --- |
| Host-owned security-scoped bookmarks | Reuses StoreLogs.kt and packaging/macos/GradleLogAccess.m | Revocation, stale bookmarks, directory replacement and absent files | Separate read-only grants for daemon logs and the specific perfdata folder. No parent folder grant |
| Native HotSpot counters | Single installation for supported JVMs | Disabled or unlinked files, GC layout variation, sensitive arguments | Validate numeric allowlist, bounds, owner, symlinks and incarnation. Compare coverage separately from accuracy |
| Bundled sandboxed XPC parser | Isolates untrusted parsing | Adds lifecycle and packaging work. No automatic access to another process's grants | Consider only after measuring isolation needs. Pass only bounded bytes |
| Embedded SSH | Avoids local external commands | Requires outbound entitlement, host verification and credential design | Evaluate under #906 while preserving Direct aliases |
| Optional Direct companion | Can fill some access gaps | Additional install, pairing, version mismatch and second-writer risk | Experimental only. Require explicit opt-in, authenticated sessions and narrow fields. Never start silently on denied access |

Keep keys, tokens, raw perfdata, private paths and command lines out of capability responses and diagnostics. Use stable reason codes. See [Apple file access](https://developer.apple.com/documentation/security/accessing-files-from-the-macos-app-sandbox) and [the Phase 1 audit](../verification/902-phase-1-architecture-audit.md).

### Fallback and revocation

Bookmarks authorize a read; native counters provide measurements; an isolated parser contains parsing risk. These are complementary parts of a provider, not interchangeable permission mechanisms. Prefer a single-installation Store path. An optional companion is never required to view processes, OS samples or existing authorized history.

1. Keep OS sampling independent and publish every valid OS field even when all JVM candidates fail. Do not request folders for native rows.
2. Direct and CLI retain their existing provider order, fallback collectors, explicit sockets and SSH semantics. This proposal adds no macOS grant dependency to Linux or Windows.
3. For Store JVM families, try an independently authorized native counter reader using a narrowly selected read-only perfdata folder. A Gradle daemon-log bookmark cannot substitute for that scope. Validate file owner, incarnation, size and layout before accepting allowlisted numeric counters. Disabled perfdata, removed files or an unsupported layout leave explicit missing/unsupported states; do not expand the grant, invoke attach tools or start a CLI.
4. An isolated bundled helper may parse the same bounded input if Phase 3 establishes a need. It cannot improve access or bypass revocation. If selected counters cannot provide a family, a previously paired, explicitly enabled companion may supply it only through the authorized ingestion contract in #905. No auto-install, prompt on refresh, silent companion startup or mismatch relaunch follows from missing data. Without that opt-in, retain the actionable unavailable result.
5. Within permitted sources apply #903 family freshness and precedence. Keep failed candidate reasons bounded and redacted. Success for GC cannot require successful heap, and failure for one family cannot erase another.

On explicit disconnect or detected revocation, the scope owner increments the grant generation, cancels pending reads, closes handles, stops security-scoped access and removes the saved grant. The publisher rejects all late results from older generations and invalidates only that source's current values. Independently authorized providers can continue; retained history follows retention policy. Restore without UI on startup, validate scope again, and request a new explicit selection if restoration fails. Never keep an open descriptor as a way around revoked authority. The current native bridge has disconnect support but does not implement this proposed generation contract; revoked-during-read behavior still needs implementation tests and installed-sandbox validation.

## Negative test specifications for #907

Extend CapabilityPolicyTest.kt, cored/internal/distribution/policy_test.go and poll/store_policy_test.go. Use fake runners, sockets, signal handlers and file openers. Assert zero forbidden calls as well as the result.

1. Force Direct flags, a custom socket and JVM fallback against a Store build. Bypass the UI to request probes, flag reads, termination, observation, external autostart, SSH dial and bridge startup. Every prohibited entry point must fail before side effects. Include the prototype mismatch launcher if retained.
2. Request remote mutations from Direct and Store. Deny before execution. Verify the Direct read-only path still works. Reject changed host keys and producer identity changes.
3. Verify Store builds hide Connections and MCP and reject stdio MCP, local HTTP MCP and background relaunch even with saved preferences. Verify authenticated loopback HTTP on Direct builds, including rejection of unauthenticated requests.
4. Exercise missing, refused, restored and revoked grants. Disconnect during a read and deliver a late sample. Assert no resurrection, no new reads, no raw content in diagnostics and no removal of previously retained history. A Gradle grant cannot authorize perfdata.
5. Mix Gradle, Kotlin, Amper, JVM and native Bazel workers and native Xcode. Deny JVM probes and preserve measured OS values including zero. Replace a PID and confirm the old sample cannot attach. Missing perfdata must never trigger hidden CLI startup.
6. Compare Direct defaults on macOS, Linux and Windows against the baseline, including help, output schemas, explicit sockets, supported control actions and SSH aliases. No macOS bridge or grant dependency may enter other platform builds.

Add table-driven provider-contract fixtures for all 15 workload/channel cells above, covering each axis separately. Check policy denial before grant inspection, a granted but missing perfdata file, unsupported native JVM families, transient timeout, partial GC without heap, and measured OS zero. Use an APP_STORE executor with a Direct client claim and the reverse pairing to prove executor authority. Assert Store HTTP allowed versus stdio denied explicitly in CapabilityPolicyTest; keep HTTP authentication and loopback binding checks separate from channel permission.

For the native bridge, specify installed signed-app checks for canceled selection, stale bookmark restoration, revoked access during a blocked read, and folder replacement/symlink escape. Assert no late publication after revocation, no leaked scope after disconnect, and no new selection dialog during refresh. Inject paths, command lines and raw counter bytes containing a sentinel and verify that responses and diagnostics expose no sentinel. These are Phase 3 acceptance specifications, not passing tests or evidence of App Review eligibility.

## Open decisions

Phase 3 must measure whether grant-backed counters cover real workloads and whether embedded SSH can support the required credentials. #905 must determine the authorized ingestion point and writer for each mode. #908 should decide whether any remaining gap warrants an optional companion, a narrower Store release or deferral. Preserve current Direct behavior pending that decision.

- Which perfdata locations can users select in the installed sandbox, and which HotSpot versions/layouts expose each required family without attach? Measure missing-file coverage separately from numeric accuracy for Gradle, Kotlin, Amper and Bazel JVMs.
- Should the desktop read and parse counters itself or pass bounded bytes to a signed parser helper? Establish scope ownership, cancellation and resource limits before choosing XPC or an in-process parser.
- How is OS-driven revocation detected while a read is in flight, and how will the scope owner notify the single publisher of a new generation? Define the exact invalidation boundary and verify it on a signed Store build.
- Which operation-specific access model replaces the build 9 Gradle-model visibility check, and which safe reason appears when the optional companion is not configured? Do not make another installation the default remedy.

See [cross-contract checks and baseline evidence](../verification/902-phase-2-contract-checks.md).
