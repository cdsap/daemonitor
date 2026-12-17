# One read-only SSH session contract

Design for [#906](https://github.com/cdsap/daemonitor/issues/906), part of [#902](https://github.com/cdsap/daemonitor/issues/902). Baseline c92e5447 and prototype e247276. No transport or entitlement changes in this phase.

## Decision proposed

Keep Direct desktop and CLI on OpenSSH. Evaluate an embedded SSH client for Store in Phase 3. Reuse Connections, the host selector, Live, diagnostics and History across transports. Remove the build 9 Settings process list only after the replacement passes the checks below. Keep Store SSH unavailable if no transport qualifies.

### Boundary and ownership

1. Connections owns nonsecret profiles. Direct passes the existing alias through unchanged after validation. A Store profile specifies host, port, account, verified host key and an opaque credential reference. An alias never identifies a process or authorizes a connection.
2. The selected host supervisor owns one cancellable session per generation. Check [provider policy](904-capability-providers.md) before network access. An embedded dial capability must be distinct from permission to execute OpenSSH. Local monitoring and retention continue independently while browsing.
3. The transport supplies bounded read-only frame exchange and close. Preserve Kotlin FrameExchange and Go FrameTransport as adapters to the same wire contract. If the Store adapter lives in the bundled Go core, expose typed operations via private IPC bound to the owning client and generation. Never expose arbitrary dial, command or URL forwarding. Closing a session closes its channel and pending requests, leaving both collectors running.
4. Authenticate the server before user authentication. Run only the fixed remote command `daemonitor-cored remote-bridge`. Require a compatible running remote collector. Never transfer binaries or start a remote collector. Reuse version 1 request IDs, GET allowlist, 1 MiB frame bound and query limits in cored/internal/remote/policy.go. Reject disallowed methods and paths both before sending and at the bridge. Serialize exchanges on one stream, bound queue and deadlines, and discard late responses.
5. Validate health before publishing. Pin the host, storage and core instance IDs and check product compatibility. Bind every response to that session and selection generation. If identity metadata is absent on a response, recheck health before exposing the result. Invalidate if identity changes. A legacy response without sufficient binding cannot establish cross-source correlation. Do not relax existing Direct validation or silently retry against a different endpoint.

### One process across surfaces

Suppose Connections selects lab at generation 7. Health pins host B, storage S and core C. The Live poll reads /v1/processes. A Gradle daemon with PID 42 and start 1000 belongs to B even if local host A has identical PID and start. Use the [metric contract](903-metric-contract.md) and retain the full incarnation on selection. Scope /v1/diagnostics and /v1/lifecycle to that process and a remote-time window. History reads /v1/processes/history and /v1/builds from the same session. Verify returned identities and filter by incarnation before attributing PID-only results. If attribution cannot be verified, show unavailable. The remote collector owns durable remote rows. No local database import or use of a remote filesystem path. Keep local history explicitly labeled when remote history is unavailable.

Direct CLI `--host lab ps`, `top` and supported history queries retain their existing output and error semantics. Neither client may issue mutations, forward agents, tunnel ports or treat remote selections as local process-control targets.

## Options and trust

| Transport | Advantages | Conditions and costs |
| --- | --- | --- |
| Direct OpenSSH | Retains aliases, user configuration, known hosts and existing authentication | Preserve batch mode, strict host checks and forwarding restrictions. Keep cored/internal/remote/ssh.go and desktop SshFrames covered by matching fixtures. |
| Embedded Store client | One Mac installation, no local executable invocation | Verify outgoing entitlement on the actual sandbox target. Use an independently verified fingerprint before first connection. Keep app-owned secrets in Keychain with a single designated owner. No implicit SSH directory import, agent socket, ProxyCommand or config execution. Unsupported alias features must be visible. Validate library updates and export compliance. |
| Optional Direct companion | Can reuse the user's OpenSSH environment | Extra installation and consent. Build 9 sends an alias and metric subset over a one-way stream. It cannot satisfy identity-bound History or diagnostics. Require authenticated, revocable, scoped read operations with the same limits before considering it. Never switch automatically on denial. |

Keep credentials, raw frames, paths, command arguments and SSH stderr out of diagnostics. Expose bounded failure categories and explicit recovery actions. The loopback handshake experiment only verified transport initiation and host pinning. It did not validate user authentication or Store approval.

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

### Phase 3 evidence and questions

Start from WatcherService.kt lines 233–333, RemoteHealthSession.kt, SshFrames.kt and cored/internal/command/remote_client.go. Test generation ownership before assigning a newly opened exchange and before publishing any response. Replace the desktop's local-clock fallback for remote windows only after testing legacy behavior.

Reuse [#749](https://github.com/cdsap/daemonitor/issues/749) and its [measurement method](../verification/1.5.0/README.md), plus [R5 evidence](ssh-r5-acceptance.md). Repeat matched Unix, guest bridge, Direct OpenSSH and candidate runs on the same workload. Separate first response from warm p50/p95, record request counts and transfer bytes at comparable layers, and check cancellation and background collector overhead. Treat historical measurements as reference only. Agree regression budgets with #907 before testing. Resolve credential ownership, per-response binding support and minimum remote version before enabling Store SSH.
