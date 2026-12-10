# R5 acceptance

Issue #748. Checked against main `7ad45d1`. This note maps each acceptance line to a receipt. The earlier notes stay the session records.

## Combinations

| Combination | What it is | Receipt |
| --- | --- | --- |
| macOS client, Linux core | Darwin 25.2.0 arm64 client. Ubuntu 26.10, Linux 7.3.0-11-generic aarch64, Lima 2.3.1 VZ guest `daemonitor-linux`. A Linux kernel, not a container and not an in-process pipe. | `ssh-macos-linux.md`, then `ssh-integrated-session.md` |
| Same path string, overlapping PID 1 | Both cores used `/tmp/daemonitor-r5/watcher.db`. PID 1 was launchd on the Mac and systemd on the guest. Host and storage ids differed. | `ssh-two-host-paths.md` |
| Local core left running | Mac core pid `3221` stayed up during the Linux browse. | `ssh-integrated-session.md` |
| Same-machine OpenSSH | OpenSSH_10.0p2 client against `sshd` on 127.0.0.1. Not a second host. | `ssh-host-key.md` |
| In-process bridge | One local core. Not an SSH login. | `ssh-real-host-evidence.md` |
| Linux client, macOS core | Not run. Nothing was listening on TCP port 22, and Remote Login was not turned on. | Recorded gap |
| Windows SSH | Not run. Unsupported until the named-pipe path passes native validation. | Recorded gap |

The live macOS-to-Linux binaries reported version `1.4.1`. The first pair was built from `a1a2488`. The session with the local core left running was built from `527d1dd`. Product version mismatch and a replaced core were exercised later, on this main, by the client tests below. Those tests are not a second live host.

## No local writes, signals, remote mutations, or direct remote reads

`ssh-two-host-paths.md` stopped the macOS core before the browse. `/tmp/daemonitor-r5/watcher.db` stayed `311296` bytes, sha256 `cb39bad6297c089005500e60b344d7ae24f2b525558432983f4e2100228c3ca9`.

`ssh-integrated-session.md` left that core running. After the browse, `process_instances` stayed 10, `process_events` stayed 12, and `observation_sessions` stayed 0. The Linux `host_id` had 0 rows in the Mac database. `process_samples` rose because the local collector kept polling. The Mac helper pid `3220` was not signaled.

A POST `/v1/sessions/open` frame on that SSH session returned 403. Guest `process_instances` stayed 1, `process_events` stayed 1, and `observation_sessions` stayed 0. `daemonitor-cli --host daemonitor-linux observe` exited 2 with `observe is not available on a remote host`. Package `remote` does not import SQLite, the process store, or a signal API (`TestRemotePackageDoesNotImportStorageOrSignals`).

## Allowlist, frames, timeout, cancellation, and redaction

`TestAllowlistRejectsMutationsAndBypasses` and `TestFrameTransportRejectsMutationsBeforeAWrite` reject mutations before a write. `TestOpenSSHArgsRejectInjection` rejects a bad alias before `ssh` starts. The live argv recorded in `ssh-integrated-session.md` is `ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no -o ClearAllForwardings=yes -- daemonitor-linux daemonitor-cored remote-bridge`.

`TestServeRejectsOversizedAndContinuesAfterMalformed` and `TestHandleTruncatesWithoutKeepingTheTail` cover oversized and malformed frames. `TestSlowReadTimesOutAndDropsTheLateBody` covers a slow read. `TestSSHClientUsesTheLocalSnapshotTimeout` gives the SSH client the same 3 second snapshot timeout as a local read. `TestServeCancelStopsTheRead` and `TestFrameTransportDoesNotRetryACanceledRequest` cover cancellation.

The live command line `-Ptoken=fixture-token-value` was returned as `-Ptoken=***` in ps, history, diagnose, and the guest `process_instances.command_line` (`ssh-integrated-session.md`).

## Host keys, reconnect, version, replaced core, and clocks

`TestLiveSSHDRejectsUnknownChangedKeyAndAuthFailure` records an unknown key, a changed key, and `Permission denied (publickey)`. BatchMode was set. No password prompt ran. The stderr did not contain a private key (`ssh-host-key.md`).

`ssh-integrated-session.md` opened a second SSH connection after the first client had exited. Linux `host_id`, `core_instance_id`, `storage_id`, and pid stayed the same, and the guest core was still pid `1489`, parent pid `1`. `TestBridgeReconnectKeepsCoreIdentityAndDropsTheOldSession` is the in-process form of that reconnect.

`TestProductVersionMismatchRejectsTheCoreBeforeBrowsing` and `TestBindRemoteClientRejectsADifferentProductVersion` reject a health `version` that is present and different from the client. `TestBoundClientDropsAResponseWhenTheCoreVersionChanges` does not publish the process list after that mismatch. A health body that omits `version` is not a mismatch. `TestBoundClientDiscardsResponseOnCoreSwitch` rejects a later response after the core instance id changes and does not publish the process list. The binding compares host, instance, and storage. Desktop uses the same two checks in `RemoteHealthSessionTest`.

The guest clock was stepped two hours with NTP off. Lifecycle `until_ms` matched `process_sampled_at_ms` and was `7198624` ms ahead of the Mac. After the clock was restored, a later pair differed by 40 ms (`ssh-integrated-session.md`).

## Concurrent clients and cleanup

`TestConcurrentLocalAndBridgeReadsKeepIdentity` keeps one host, instance, and storage identity across a local read and a bridge read. In the live session the Mac and Linux identities stayed the ones in the table in `ssh-integrated-session.md`. Closing the SSH client left the guest core running.

## Gaps

A Linux client reading the macOS core was not run. Windows SSH was not used. Both stay capability gaps. The macOS-to-Linux guest is a virtual machine with its own kernel, and the same-machine `sshd` run is not that guest.
