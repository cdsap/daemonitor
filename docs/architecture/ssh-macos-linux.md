# macOS client, Linux core

Issue #784. Both binaries were built from `a1a2488` and report version `1.4.1`.

## Machines

The client is this Mac: Darwin 25.2.0 arm64, macOS 26.2. The core is Ubuntu 26.10, Linux 7.3.0-11-generic aarch64, running as a Lima 2.3.1 VZ guest named `daemonitor-linux`. VZ boots a Linux kernel. The system OpenSSH client on the Mac reached the guest `sshd`. This is not a container, not an in-process pipe, and not a second physical machine.

The SSH alias was `daemonitor-linux`. The client process argv was:

```
ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no -o ClearAllForwardings=yes -- daemonitor-linux daemonitor-cored remote-bridge
```

No host-key material and no private key are recorded here.

## What the remote reads returned

`daemonitor-cli --host daemonitor-linux` read the Linux core. A local core on the Mac, stopped before these reads, had a different identity. The database path string on both was `/tmp/daemonitor-r5/watcher.db`.

| | macOS core | Linux core |
| --- | --- | --- |
| `host_id` | `7d133db08e4c8b200287757974cd2a95f1f673e78cdcf8c6cee3a2af1d2ca4cc` | `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66` |
| `core_instance_id` | `6dd9211d9f94f84a00489115d3271eba680316dec5608d945cae33ef9e85119f` | `f2f2df84670c0e5b7426391dfca9865542a322d61d14ed0fe1541a42e2b07f67` |
| `storage_id` | `d3acd795be352530107fcfe49c769d08e6986c251d5fd68788d6df3928b5a354` | `1a4edd40175743d41b404a2419dd7e6af67490ccf9c53d516a564ae177fa52b6` |
| `version` | `1.4.1` | `1.4.1` |
| core pid | `85447` | `2025` |

- `GET /v1/health` returned the Linux row above. `status` was `ok`.
- `GET /v1/processes` listed Linux pids `3063` (`bash`), `3066` (`GradleDaemon`), and `3194` (`GradleDaemon`), each with type `GRADLE_DAEMON`. Capabilities reported `platform` `linux/arm64`. The Mac snapshot's pids were not in this list.
- `GET /v1/processes/history` for pid `3194` returned that `GradleDaemon` process from the Linux core.
- `GET /v1/diagnostics` for pid `3194` carried identity `host_id` `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66`, `pid` `3194`, and `create_time_ms` `1796742797750`.
- `GET /v1/lifecycle` returned `host_id` `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66` and no lanes. The limitation was `unobserved_processes_are_omitted`. Rows in `process_instances` for pids `3066` and `3194` are stored under host id `lima-daemonitor-linux`, the collector's host name, not the health hash the lifecycle query uses.

## After the client disconnected

The Linux core stayed pid `2025`. A health read on the guest, through the guest's own socket, returned the same `host_id`, `core_instance_id`, and `storage_id` as the SSH health read.

## Reverse direction

A Linux client reading the macOS core was not run. Nothing was listening on TCP port 22 on this Mac, and Remote Login was not turned on.

## After the health host id fix

Main `0c13ea1` stores new samples under the health `host_id`. The same guest was started again with a core built from that commit. `daemonitor-cli --host daemonitor-linux lifecycle` for pid `1750` (`GradleDaemon`) returned one lane. Its `host_id` was `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66`, the same value as health. `exit_time_ms` was null. `create_time_ms` was `1796785605760`, `first_observed_ms` was `1796785606188`, and `last_observed_ms` was `1796785618203`. The row in `process_instances` uses that same health id. The earlier empty lane list stays the record of the core before this fix.

## Outside this session

Clock skew was not compared in this session. A later comparison is in `ssh-integrated-session.md`. Windows SSH was not used. The acceptance map is `ssh-r5-acceptance.md`.
