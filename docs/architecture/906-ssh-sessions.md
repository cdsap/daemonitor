# One read-only SSH session contract

Design for [#906](https://github.com/cdsap/daemonitor/issues/906), part of [#902](https://github.com/cdsap/daemonitor/issues/902). Baseline c92e5447 and prototype e247276. No transport or entitlement changes in this phase.

## Decision proposed

Keep Direct desktop and CLI on OpenSSH. Evaluate an embedded SSH client for Store in Phase 3. Reuse Connections, the host selector, Live, diagnostics and History across transports. Remove the build 9 Settings process list only after the replacement passes the checks below. Keep Store SSH unavailable if no transport qualifies.

### Boundary and ownership

1. Connections owns nonsecret profiles. Direct passes the existing alias through unchanged after validation. A Store profile specifies host, port, account, verified host key and an opaque credential reference. An alias never identifies a process or authorizes a connection.
2. The selected host supervisor owns one cancellable session per generation. Check [provider policy](904-capability-providers.md) before network access. An embedded dial capability must be distinct from permission to execute OpenSSH. Local monitoring and retention continue independently while browsing.
3. The transport supplies bounded read-only frame exchange and close. Preserve Kotlin FrameExchange and Go FrameTransport as adapters to the same wire contract. If the Store adapter lives in the bundled Go core, expose typed operations via private IPC bound to the owning client and generation. Never expose arbitrary dial, command or URL forwarding. Closing a session closes its channel and pending requests, leaving both collectors running.
4. Authenticate the server before user authentication. Run only the fixed remote command `daemonitor-cored remote-bridge`. Require a compatible running remote collector. Never transfer binaries or start a remote collector. Reuse version 1 request IDs, GET allowlist, 1 MiB frame bound and query limits in cored/internal/remote/policy.go. Reject disallowed methods and paths both before sending and at the bridge. Serialize exchanges on one stream, bound queue and deadlines, and discard late responses.
5. Validate health before publishing. Pin the host, storage and core instance IDs and check product compatibility. Bind every response to that session and selection generation. Preserve Direct's existing health rechecks; for a new Store adapter require sufficient response binding as specified below. Invalidate if identity changes. A legacy response without sufficient binding cannot establish cross-source correlation. Do not relax existing Direct validation or silently retry against a different endpoint.

### One process across surfaces

Suppose Connections selects lab at generation 7. Health pins host B, storage S and core C. The Live poll reads /v1/processes. A Gradle daemon with PID 42 and start 1000 belongs to B even if local host A has identical PID and start. Use the [metric contract](903-metric-contract.md) and retain the full incarnation on selection. Scope /v1/diagnostics and /v1/lifecycle to that process and a remote-time window. History reads /v1/processes/history and /v1/builds from the same session. Verify returned identities and filter by incarnation before attributing PID-only results. If attribution cannot be verified, show unavailable. The remote collector owns durable remote rows. No local database import or use of a remote filesystem path. Keep local history explicitly labeled when remote history is unavailable.

Direct CLI `--host lab ps`, `top` and supported history queries retain their existing output and error semantics. Neither client may issue mutations, forward agents, tunnel ports or treat remote selections as local process-control targets.

### Contract to implement after Phase 2

Keep selection, connection and presentation separate. `HostDirectory` remains the host catalog and generation owner; `WatcherService` supervises acquisition and cancellation; `RemoteHealthSession` pins identity and compatibility. The Go command layer retains local bootstrap when `--host` is absent and uses the same remote policy when it is present. The clients share a protocol and acceptance fixtures, not a cross-process singleton or a new process list.

The proposed adapter opens a profile under a cancellation scope, exchanges one allowed GET with a request deadline, and closes idempotently. It returns a body associated with the selected generation, pinned identity and receipt time, or a bounded failure category. Credentials stay inside the dialer. Views receive validated read results, never SSH handles or credential references. All Live, diagnostics, lifecycle and History requests for a selection use this adapter. History must not fall through to the local repository when a remote endpoint fails.

On selection, increment generation and invalidate rows, details, charts and pending History results before dialing. Assign an exchange only if its generation is still current; otherwise close it immediately. Check the generation again after every suspension and before publication. Allow one in-flight exchange on a stream with a bounded queue; cancel queued requests on close. Preserve the existing three-second snapshot timeout for Direct. A timed-out or desynchronized stream is closed rather than reused for its late response.

For a new Store adapter, require response identity binding sufficient to detect a core replacement during a read. A health read before or after an unbound body alone cannot prove which core produced it. Such a legacy response cannot authorize correlation or enable the new adapter; show the affected operation as unavailable. Preserve the existing Direct legacy behavior pending a versioned migration. This is a proposed stronger gate, not a claim that current frames include identity on every response.

Do not stop or reconfigure the local collector when selecting a remote host. A disconnect keeps the remote target selected with a disconnected status and empty Live rows; it does not silently relabel local rows as remote. Selecting **This Machine**, including removal of the selected alias, cancels the remote generation and resumes presentation from the next successful local poll. Clear remote selection and delta baselines first. Local collection and retention continue throughout; a local poll failure shows its own unavailable state. Do not replay an old local snapshot as fresh.

## Options and trust

| Transport | Advantages | Conditions and costs |
| --- | --- | --- |
| Direct OpenSSH | Retains aliases, user configuration, known hosts and existing authentication | Preserve batch mode, strict host checks and forwarding restrictions. Keep cored/internal/remote/ssh.go and desktop SshFrames covered by matching fixtures. |
| Embedded Store client | One Mac installation, no local executable invocation | Verify outgoing entitlement on the actual sandbox target. Use an independently verified fingerprint before first connection. Keep app-owned secrets in Keychain with a single designated owner. No implicit SSH directory import, agent socket, ProxyCommand or config execution. Unsupported alias features must be visible. Validate library updates and export compliance. |
| Optional Direct companion | Can reuse the user's OpenSSH environment | Extra installation and consent. Build 9 sends an alias and metric subset over a one-way stream. It cannot satisfy identity-bound History or diagnostics. Require authenticated, revocable, scoped read operations with the same limits before considering it. Never switch automatically on denial. |

Keep credentials, raw frames, paths, command arguments and SSH stderr out of diagnostics. Expose bounded failure categories and explicit recovery actions. The loopback handshake experiment only verified transport initiation and host pinning. It did not validate user authentication or Store approval.

### Credential and compatibility responsibilities

| Concern | Direct OpenSSH | Proposed embedded client | Optional companion |
| --- | --- | --- | --- |
| Credential owner | User and OpenSSH own keys and authentication configuration. Pass the validated alias unchanged; do not parse, copy or migrate key material. | One designated app-side Keychain owner resolves an opaque reference only at authentication. A bundled-core adapter receives a scoped authentication operation, not a persistent key copy. Exact IPC and signing design remains open. | Companion and OpenSSH own SSH credentials. Store owns only its revocable pairing authorization. Never send SSH credentials through the pairing stream. |
| Server trust | Retain `StrictHostKeyChecking=yes`, `UpdateHostKeys=no`, batch mode and the existing known-hosts behavior. | Verify a separately confirmed public fingerprint before sending user credentials. Unknown and changed keys require explicit verification; rotation never follows a network response automatically. | OpenSSH verifies the remote server; authenticated local pairing separately binds the companion, selected host and generation. Pairing alone does not verify a remote host. |
| Stored data | Alias catalog only. | Profile and opaque reference only; secret material stays in Keychain. | Nonsecret profile and pairing reference only; pairing secrets belong in a secret store. |
| Unsupported features | Preserve existing alias resolution and user configuration, including existing routing behavior. Keep agent forwarding and port forwarding disabled. | No implicit OpenSSH alias/config equivalence, local agent access, executable config hooks, arbitrary commands or tunnels. Report unsupported routing/authentication explicitly. | Build 9's metric stream lacks bound diagnostics, lifecycle and History. These remain unavailable until a full read-only adapter qualifies. |

No transport may put private keys, passphrases, authentication tokens or pairing secrets in metric frames, process sample storage, alias catalogs, History, logs or failure telemetry. Public host fingerprints are trust metadata, not metric fields; restrict them to connection settings. Test redaction with synthetic sentinels only. Raw transport errors require classification before reaching new shared UI or telemetry; current Direct stderr presentation is baseline behavior, not evidence of complete sanitization.

There are three separate version gates: frame version 1, product compatibility and endpoint/capability support. Current `RemoteHealthSession.accept` rejects a present nonmatching product version but accepts an omitted version; `command.bindRemoteClient` delegates to `client.Bind`. Preserve those Direct semantics. For the new Store adapter propose an explicit matching client/core product version, complete host/storage/core identity and identity-bound responses; no numeric minimum release can be declared until those capabilities ship. Require the already-running collector and `remote-bridge` executable. Missing bridge, unsupported frame/product version, absent binding, or missing History/diagnostics support yields an explicit unavailable reason, without installing, upgrading or launching a collector. Never substitute Live values for absent retained data.

## Failure and acceptance scenarios

| Injected event | Required outcome |
| --- | --- |
| Unknown or changed host key | Refuse credentials and bridge startup. Require explicit out-of-band verification. No automatic replacement or downgrade. |
| Missing bridge, wrong version or rejected credentials | No rows or remote installation. Distinguish failure causes. Preserve local collection. |
| Switch B to A during diagnostics | Increment generation, cancel B and clear B selection. Reject B's delayed completion and show A's current snapshot even for identical PID and start. |
| B restarts with core D or storage changes | Invalidate pending results and delta baselines. Require a new validated session. Never join by alias or database path. |
| Remote clock four days behind | Use remote snapshot time for windows and source age. A 20 s old sample with a 30 s budget expires after 10 s of receiver elapsed time. Replays cannot renew it. Unknown remote time means unavailable time-sensitive queries. |
| Dropped stream or timeout | Clear live rows and mark disconnected. Retry transient failures only under the client's existing policy. Reconnect with fresh generation, host verification and identity pinning. Local selection remains available. |
| Malformed, oversized or mutating frame | Reject before privileged work. Close a desynchronized stream. Verify no collector mutation, no secret output and no replay after cancellation. |

### Deterministic regression specifications

These are Phase 3 test specifications, not implemented behavior. Use fake frame exchanges, a controllable receiver monotonic clock and disposable stores. Parameterize qualified adapters over the same fixtures. Keep Direct CLI output/exit-code fixtures unchanged. Existing tests below are partial coverage; passing them does not pass the new contract.

| ID and fixture | Steps and assertions | Existing anchor / required extension |
| --- | --- | --- |
| SSH-01: overlapping incarnations | Local A and remote B both have PID 42, start 1000, but different RSS. Select B and load Live, diagnostics and History. Assert every result belongs to B's host/storage/core and incarnation; zero B samples or builds enter A's store. Switch to A while B's detail and History reads are held. Release B; assert no B publication and A resumes on its next successful poll. | `HostDirectoryTest`, `WatcherServiceTest`, `remote/evidence_test.go`; add cross-surface equal-PID fixtures and local write counters. |
| SSH-02: key rejection | Fake unknown, changed and explicitly reverified host keys. Before verification assert zero user-authentication attempts, zero bridge commands and zero rows. Reconnect only after explicit trust action; preserve strict OpenSSH argv. | `TestOpenSSHArgsRejectInjection`; historical live key receipts in R5. Add embedded and companion trust-order fixtures without reading real keys. |
| SSH-03: core replacement | Accept B/S/C, hold a process response, then replace C with D. Independently repeat with a changed host ID and storage ID. Reject pending results and clear rows, details, charts and deltas. A fresh generation may pin D; reject all completions from C. A response with missing binding cannot pass the new adapter gate. | `RemoteHealthSessionTest`, `TestBoundClientDiscardsResponseOnCoreSwitch`; extend to replacement during reads and History. |
| SSH-04: skew and replay | Set B's clock four days behind A. At receipt, a metric is 20 s old under B's snapshot clock with a 30 s budget. Advance receiver monotonic time by 10 s: expire it. Repeat the frame, reconnect, then jump A's wall clock: none renews age. Use B's timestamps for diagnostics/History windows. Missing remote time yields unavailable, never A's wall clock. | `RemoteLifecycleTest`, `TestBridgeForwardsCoreClockUnchanged`; add receiver expiry/replay tests using #903/#905 semantics. |
| SSH-05: disconnect and recovery | After B is ready, inject EOF, timeout and an authentication failure separately. On detection clear all B live rows and selected details, cancel queued reads and close the exchange. Preserve explicitly retained History as historical, with disconnected status. Advance local polls and assert A's collection/retention continues. Select This Machine, assert the next A snapshot appears. Reconnect B with a new generation and fresh validation; reject delayed old frames. | `SshFramesTest`, `WatcherServiceTest` switching/removal tests; add stale-row and continuing-local-writer assertions. |
| SSH-06: delayed dial and removal | Hold B's dial; select A or another remote, then complete B's dial. Close B exactly once without assigning it to the current session. Remove a nonselected alias without disruption; remove the selected alias and resume A. | `HostDirectoryTest`, `WatcherServiceTest`; add acquisition race and idempotent cleanup assertions. |
| SSH-07: compatibility and privacy | Vary frame version, present/absent/mismatching product version, missing identity, bridge and endpoint availability. Assert Direct's existing compatibility behavior and the stronger proposed Store gates separately. Inject synthetic credential sentinels into transport errors; assert absence from metrics, storage and telemetry. Reject mutations before any write and at the bridge. | `RemoteHealthSessionTest`, command remote tests and remote policy tests; add capability negotiation and sanitized failure fixtures. |

For SSH-05, stale rows disappear when failure is detected, including during a retry; do not wait for the next successful snapshot. While a healthy stream repeats an old snapshot, source-age expiry removes expired current values independently of connectivity. Retained History follows #905 retention and remains labeled with its original host and timestamps. Loss of connectivity never fabricates process-exit events or deletes durable remote history.

### Phase 3 evidence and questions

Start from WatcherService.kt lines 233–333, RemoteHealthSession.kt, SshFrames.kt and cored/internal/command/remote_client.go. Test generation ownership before assigning a newly opened exchange and before publishing any response. Replace the desktop's local-clock fallback for remote windows only after testing legacy behavior.

Reuse [#749](https://github.com/cdsap/daemonitor/issues/749) and its [measurement method](../verification/1.5.0/README.md), plus [R5 evidence](ssh-r5-acceptance.md). Repeat matched Unix, guest bridge, Direct OpenSSH and candidate runs on the same workload. Separate first response from warm p50/p95, record request counts and transfer bytes at comparable layers, and check cancellation and background collector overhead. Treat historical measurements as reference only. Agree regression budgets with #907 before testing. Resolve credential ownership, per-response binding support and minimum remote version before enabling Store SSH.

The #749 receipts used six batches of 51 serial reads per endpoint/mode: one first response and 50 warm reads, pooling 300 warm observations. Reuse that split and rotate mode order. Its SSH warm p50/p95 was 1.231/2.521 ms for processes and 1.335/2.072 ms for diagnostics on the measured VM route. These are historical observations, not acceptance thresholds. Compare transfer counts at the same layer; OpenSSH's `Transferred` counts omit lower-layer headers. R5 additionally establishes continued local collection and no remote-host imports on one macOS-to-Linux route. Linux-to-macOS, Windows SSH, installed Store authentication and embedded-client parity remain unverified.

Open questions for #902 before production work:

- Which embedded implementation can authenticate under the signed Store sandbox, and which process owns Keychain access and any authentication IPC? Verify the entitlement and credential lifecycle, including revocation, on the actual target.
- Can the bridge supply identity-bound responses and capability negotiation without breaking Direct clients? Choose the first qualifying product version and test legacy compatibility before setting a minimum.
- Does a companion justify installation and pairing costs after embedded coverage is measured? Specify pairing scope, revocation and reconnect behavior before offering it; no automatic fallback on denial.
- What bounded queue size, source expiry and retry budget satisfy the measured #907 workload? Agree concrete limits before enabling a new transport; do not infer them from the historical latency figures.

Phase 2 completion means the proposal and scenarios above are recorded. Transport implementation, new protocol/schema fields, Store enablement, removal of the Settings list and release qualification remain later work.

### Focused baseline validation · 17 December 2026

The existing Go tests below passed in this worktree. They characterize the reusable baseline only; SSH-01 through SSH-07 remain specifications. No production behavior or executable test was changed in this documentation task.

```sh
cd cored
go test -count=1 ./internal/remote ./internal/client ./internal/command \
  -run '^(TestOpenSSHArgsRejectInjection|TestAllowlistRejectsMutationsAndBypasses|TestFrameTransportRejectsMutationsBeforeAWrite|TestBridgeReconnectKeepsCoreIdentityAndDropsTheOldSession|TestBridgeForwardsCoreClockUnchanged|TestBoundClientDiscardsResponseOnCoreSwitch|TestProductVersionMismatchRejectsTheCoreBeforeBrowsing|TestBoundClientDropsAResponseWhenTheCoreVersionChanges|TestHostRejectsAnExplicitSocketAndObserve|TestSSHClientUsesTheLocalSnapshotTimeout|TestBindRemoteClientRejectsADifferentProductVersion)$'
```

Attempted focused Kotlin validation with cached Gradle 9.6.1, offline dependencies and an isolated Gradle home, targeting `RemoteHealthSessionTest`, `RemoteLifecycleTest`, `HostDirectoryTest`, `WatcherServiceTest` and `SshFramesTest`. Gradle failed before project configuration because the sandbox denied the `FileLockContentionHandler` socket (`java.net.SocketException: Operation not permitted`). No Kotlin test result follows from that attempt. The host should rerun these targets; the full repository suite was not run here.
