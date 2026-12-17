# Phase 1 · Where the Mac App Store prototype diverges

[Issue #902](https://github.com/cdsap/daemonitor/issues/902) · 17 December 2026 · macOS arm64

**Keep the Direct collector and CLI as the comparison baseline.** Reuse the existing host session and snapshot paths. Treat build 9 as evidence that data can cross the sandbox boundary. Defer adopting its second process list, desktop metric merge and temporary collector as permanent architecture.

## Scope and evidence

Fetched origin/main at c92e5447dd95d57be902a537d0eb89f1328ed33c. It is the merge base of the local build 9 commit e2472761bbf3feed7ff85a58503e1ef57c366dbf. Untracked experiments and the separate Windows release worktree are excluded. Run `git diff --numstat c92e5447 e247276` to reproduce.

| Files | Count | Added | Deleted |
| --- | ---: | ---: | ---: |
| Runtime and module metadata | 11 | 628 | 6 |
| Automated tests | 3 | 281 | 0 |
| Research scripts and notes | 8 | 659 | 0 |

The new Go sender, wire model and Kotlin receiver account for 560 of 628 runtime additions. The largest change is a second data path. The poller, SQLite writer and primary SSH transports are unchanged. References below use build 9 line numbers. Kotlin filenames refer to their unique production sources.

## Where data travels

| Path | Existing ownership | Build 9 impact |
| --- | --- | --- |
| Direct desktop, default | DesktopLaunchOptions.kt:23–54 prefers Go. poll/poll.go:504 produces a snapshot. monitoring/coordinator.go:35–47 attempts host-scoped persistence. GoCoreProcessSource and GoCoreSnapshotParser supply desktop processes. | The G1 parser now accepts older total capacity wording. The shared model and Live inspector add GC fields for both channels. |
| Direct alternate modes | DesktopLaunchOptions also allows JVM collection and explicit sockets. MonitoringMode.kt:60–92 assigns sample ownership by mode. | Preserve these paths. A design assuming Go always owns every desktop sample would regress alternate modes. |
| Store local | Launch options require the signed bundled core. StoreLogs reads granted Gradle logs in the host. HostGradleLogs aggregates builds but leaves process samples to Go. | DesktopLaunchOptions.kt:51 wraps only the Store process source. StoreHeap.kt:23,122–199 joins companion values by PID, start and JVM type after the core snapshot. |
| Direct CLI | command/remote_client.go selects local bootstrap or SSH. The CLI reads core responses independently of the desktop. | command/command.go:296 adds companion and share-heap. share_heap.go:130–145,203–237 can start another Mac collector with a private socket and temporary database on local version mismatch. |
| Direct SSH | WatcherService.kt:67–71,234 uses SshFrames and RemoteHealthSession. Go CLI uses remote/dial.go and its own client bind. Both already have transport and identity checks. | Store companion reuses the CLI connection, then sends a subset. StoreHeap.kt:112–120 pins the alias in this stream. SettingsScreen.kt:250–275 renders up to 20 rows by RSS. No remote HostTarget, Live, diagnostics or History integration on this path. |

Go paths above and below are relative to cored/internal unless otherwise stated.

## Findings in priority order

1. **Live and retained samples can disagree.** PollMonitoring.kt:56–61 writes only when persistsSamples is true. HostGradleLogs explicitly sets it false. The enriched Live row never returns to the Store core writer (store/store.go:779). A temporary DIRECT database is separate and deleted on normal cleanup. Decide which component owns enrichment before persistence. Enabling a second desktop writer risks duplicate samples.
2. **The companion duplicates metric policy.** shared_metrics.go:52–113 filters on a fresh heap, even for independently useful GC or pool data. StoreHeap.kt applies additional freshness checks and field-by-field precedence. A stale but available local heap can win while other fields come from newer samples. Remote snapshots use the remote clock. Define availability, provenance and expiry per metric family. Retain the privacy allowlist, authenticated transport and bounded frames if the bridge survives.
3. **Remote monitoring has two user experiences.** A single StoreHeap session selects local or remote. The remote list never enters the normal host selector. An alias identifies the display, while the CLI pins the actual core. Preserve host, core and process incarnation identity through any new transport. A matching PID alone must never cause a cross-host join.
4. **GC count gaps predate the prototype.** heap/parse.go:482–495 sets FullGCCount and optional ConcurrentGCCount but leaves TotalGCCount unset. The successful jcmd path calls supplementGCTimes (heap/probe.go:355,526–539), which copies legacy old counts and timing but omits the explicit full and concurrent counts. poll/poll.go:593–595 forwards whatever it receives. Build 9 surfaces these gaps in LiveMonitorScreen.kt:883–887 and Settings. A null matching null in a parity test does not establish coverage. Check known nonzero fixtures for each probe path before defining total counts.
5. **Gradle permission state and companion visibility are coupled.** SettingsScreen.kt:250 uses the presence of a Gradle access model to expose pairing, even for Bazel or SSH. This tests model presence, not whether a folder was granted. Give each feature its own availability reason.

## Capability inventory

| Capability | Direct and CLI baseline | Store and build 9 |
| --- | --- | --- |
| Gradle, Kotlin, Amper, Bazel, Xcode discovery | Shared Go classification and OS samples by default | Same poller subject to macOS visibility. CPU and RSS are distinct from heap. |
| JVM heap, GC, metaspace | Eligible JVMs via local probes. Bazel can use an embedded JDK. | Built-in external probes disabled. Local sharing requires matching fresh JVM samples. Native Xcode and native Bazel workers have no JVM heap. |
| Logs and builds | Normal discovery or configured source | Host read-only bookmark for Gradle logs. A valid grant does not guarantee a file for every PID. |
| SSH and history | Desktop host sessions and CLI read-only bridge | Built-in SSH blocked. Companion displays a remote snapshot only. |
| MCP | Desktop stdio and local HTTP have separate gates | Local HTTP is allowed by policy. Stdio is blocked. WatcherService.kt:94–110 and DaemonitorMcpHttpServer.kt:40 correct the earlier assumption that all MCP is disabled. |
| Control and launch | Direct policy allows diagnostics, commands, termination and relaunch where supported | Keep Store restrictions in the executing processes. Preserve the bundled collector startup path. |

Enforcement spans CapabilityPolicy.kt:7–15, DesktopLaunchOptions, WatcherService, RelaunchCommand and distribution.Restricted in Go. Inspect poll/jvm_schedule.go:61, heap/probe.go:166,231,612, heap/flags.go:40, remote/dial.go:31, command/observe.go:30,59, tui/terminate.go:21 and bootstrap/start_{unix,windows}.go:14. Multiple enforcement points protect separate processes. Consolidate their semantics and tests without relying solely on UI gating.

## Reproducible regression check

Export each revision's cored subtree separately with git archive. From each extracted cored directory run the following with Go 1.27.5.

```sh
GOWORK=off go build -o ../cli ./cmd/daemonitor-cli
../cli --help > ../help
GOWORK=off go test ./internal/{command,heap,poll,remote,distribution,render}
go test -count=3 -run '^TestSnapshotMixedBazelJVMAndNativeProcesses$' ./internal/poll
go test -count=1 ./internal/poll
```

Both binaries built. Help differed only by two added commands. Command, heap, remote, distribution and render packages passed on both. Poll failed initially on main and passed initially on build 9. Both failed at least once in three focused trials and failed the full poll rerun. bazel_probe_test.go:122 received an empty embedded JDK path. The poll directory is identical. The cause remains open. Instrument process readiness, argv retrieval, classification and timeout in bazel_jdk.go:15–42 before attributing a regression.

This audit did not validate all CLI schemas, desktop rendering, installed sandbox behavior, other operating systems or App Review eligibility.

## Questions for Phase 2

- How can an authorized sample enter one host-scoped snapshot before persistence, with a single writer and explicit missing-data reasons?
- Can the existing desktop host session accept a different SSH transport without another process list or changing Direct OpenSSH semantics?
- Which capabilities genuinely need an external companion after testing selected-folder counters and embedded SSH? Keep the companion decision open until coverage measurements include missing JVM files.
- Which contract tests will freeze Direct and CLI behavior, including JSON fields, exit codes, non-macOS builds, local controls and the distinction between zero and unavailable?

No production change, release decision or upload is part of this audit.
