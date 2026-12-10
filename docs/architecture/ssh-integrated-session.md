# Integrated SSH session

Issue #748. Both binaries were built from `527d1dd` and report version `1.4.1`.

## Machines

The client is this Mac: Darwin 25.2.0 arm64, macOS 26.2 (25C56). The core is Ubuntu 26.10, Linux 7.3.0-11-generic aarch64, a Lima 2.3.1 VZ guest named `daemonitor-linux`. The guest has its own filesystem. This is the same kind of guest as `ssh-macos-linux.md`: a Linux kernel, not a container and not an in-process pipe.

The local macOS core stayed running for the whole browse. Its socket was `/tmp/daemonitor-r5/core.sock`. Both cores used the database path string `/tmp/daemonitor-r5/watcher.db`.

The product client argv, captured while `ps` ran, was:

```text
ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no -o ClearAllForwardings=yes -- daemonitor-linux daemonitor-cored remote-bridge
```

## Identities stay different

| | macOS core | Linux core |
| --- | --- | --- |
| `host_id` | `7d133db08e4c8b200287757974cd2a95f1f673e78cdcf8c6cee3a2af1d2ca4cc` | `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66` |
| `core_instance_id` | `85e21b727f2a1383143013b0b61abb12ddf32adfb35a0b4efaf3ecd3afcddca9` | `850c66352ddf6d46dd5a0f22ce2552b0246b24508fe17050fcb09d937e2049e3` |
| `storage_id` | `d3acd795be352530107fcfe49c769d08e6986c251d5fd68788d6df3928b5a354` | `00fb0f70f1bb4535b862accb8e1e23a463e9dda828c7fd7d2e1613de8fa26d1c` |
| `db_path` | `/tmp/daemonitor-r5/watcher.db` | `/tmp/daemonitor-r5/watcher.db` |
| `version` | `1.4.1` | `1.4.1` |
| core pid | `3221` | `1489` |

A second SSH connection, after the first client process had exited, returned the same Linux `host_id`, `core_instance_id`, `storage_id`, and pid. The guest core was still pid `1489`, parent pid `1`.

The product snapshots shared no PID. PID 1 was `/sbin/launchd` on the Mac and `systemd` on the guest. Neither snapshot included PID 1.

## The local core kept its own database

The Mac helper pid `3220` (`/bin/sh /tmp/daemonitor-r5/GradleDaemon`) was started at 16:47:08 local time and was still in that state after the browse. Its `process_instances` row uses the Mac health `host_id`. The browse did not signal it.

Before the remote reads, `process_instances` had 10 rows, `process_events` had 12, and `observation_sessions` had 0. `process_samples` had 207. The main database file was still the earlier 311296-byte file, sha256 `cb39bad6297c089005500e60b344d7ae24f2b525558432983f4e2100228c3ca9`. New samples were in the WAL file, 2253672 bytes, sha256 `4d13d492be6c27adf043e5860d2227708c5730305e27e5276fb3631015a7a60b`.

After the browse the local collector had checkpointed. The main file was 704512 bytes, sha256 `76d416791edc0eef736a39d64195c375efc6e2a46162acf3412d280fe437c811`. The WAL was 4136512 bytes, sha256 `a9cf46153531efb76d1867f360f5db3c3337c1da475a9f04c84a47973451aefb`. `process_samples` had risen to 382. `process_instances` stayed 10, `process_events` stayed 12, and `observation_sessions` stayed 0. The Linux `host_id` had 0 rows. `core_storage_identity` was still the Mac `storage_id` and the Mac `core_instance_id` above.

## Remote reads and a rejected mutation

`daemonitor-cli --host daemonitor-linux ps` listed one process, pid `1488`, type `GRADLE_DAEMON`. The command line was `/bin/sh /home/inaki.guest/GradleDaemon -Ptoken=***`. The process had been started with `-Ptoken=fixture-token-value`. That fixture value is absent from the ps, history, and diagnose JSON, and from the guest `process_instances.command_line`, which stores the same redacted line.

History for pid `1488` used `since_ms` `1796808825601` and returned that process. Diagnose carried identity `host_id` `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66`, `pid` `1488`, and `create_time_ms` `1796809619160`, with `since_ms` `1796807925601` and `until_ms` `1796809725601`.

Lifecycle returned one lane. `host_id` matched health. `since_ms` was `1796808825601` and `until_ms` was `1796809725601`. `create_time_ms` was `1796809619160`, `first_observed_ms` was `1796809619583`, and `last_observed_ms` was `1796809725601`. `exit_time_ms` was null. The limitation was `unobserved_processes_are_omitted`.

A POST frame sent on the same SSH command, `{"version":1,"id":"mut1","method":"POST","path":"/v1/sessions/open"}`, came back `{"version":1,"id":"mut1","status":403,"error":"method \"POST\" is not allowed"}`. Across that frame the guest `process_instances` stayed 1, `process_events` stayed 1, and `observation_sessions` stayed 0. `process_samples` went from 59 to 61, which is the guest collector's own poll. `daemonitor-cli --host daemonitor-linux observe` exited 2 with `observe is not available on a remote host`.

## Clocks

Before any clock change, the Mac clock was `1796809697665`, a guest `date` read was `1796809697969`, and Linux `process_sampled_at_ms` was `1796809697608`. The three agreed within one second.

The guest NTP client was then turned off and the guest clock was set two hours ahead. Linux `process_sampled_at_ms` and the lifecycle `until_ms` were both `1796816969597`. The Mac clock at that read was `1796809770973`. The core time was `7198624` ms ahead of the Mac, just under two hours. `since_ms` was `1796816069597`, fifteen minutes before `until_ms`. `exit_time_ms` stayed null. The Linux `host_id` and core pid stayed the same.

The guest clock was then set back and NTP was turned on. A later pair differed by 40 ms.

## Outside this session

A Linux client reading the macOS core was not run. Nothing was listening on TCP port 22, and Remote Login was not turned on. Windows SSH was not used. The acceptance map is `ssh-r5-acceptance.md`.
