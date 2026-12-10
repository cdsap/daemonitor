# Same database path, overlapping PID

Issue #785. Both binaries were built from `a1a2488` and report version `1.4.1`. The SSH session is the one in `ssh-macos-linux.md`: this Mac reading an Ubuntu guest. This note is the path and PID comparison from that session.

## Machines

The client machine is Darwin 25.2.0 arm64, macOS 26.2. The other machine is Ubuntu 26.10, Linux 7.3.0-11-generic aarch64, a Lima 2.3.1 VZ guest named `daemonitor-linux`. The guest has its own filesystem. The path string was set to the same text on both: `/tmp/daemonitor-r5/watcher.db`.

## Identities stay different

| | macOS core | Linux core |
| --- | --- | --- |
| `host_id` | `7d133db08e4c8b200287757974cd2a95f1f673e78cdcf8c6cee3a2af1d2ca4cc` | `2ae764d8923cecfa107a7c071f5c3fc0f21ef59e9c272cbc55a86190f4956e66` |
| `storage_id` | `d3acd795be352530107fcfe49c769d08e6986c251d5fd68788d6df3928b5a354` | `1a4edd40175743d41b404a2419dd7e6af67490ccf9c53d516a564ae177fa52b6` |
| `db_path` | `/tmp/daemonitor-r5/watcher.db` | `/tmp/daemonitor-r5/watcher.db` |

The path strings are equal. The host ids and storage ids are not.

## The overlapping PID

PID `1` was live on both machines at the same time: `/sbin/launchd` on the Mac and `systemd` on the guest. The product snapshots did not share a PID. The Mac list was pids `30440` (`java`), `52342` (`java`), and `85448` (`bash`). The Linux list, from `daemonitor-cli --host daemonitor-linux ps`, was pids `3063` (`bash`), `3066` (`GradleDaemon`), and `3194` (`GradleDaemon`). None of the Mac pids appeared on the Linux list, and none of the Linux pids appeared on the Mac list.

The Mac helper pid `85448` was still running after the remote browse. The browse did not signal it.

## The client database

The macOS core was stopped before the browse so its collector could not write during the comparison. The file `/tmp/daemonitor-r5/watcher.db` stayed `311296` bytes, sha256 `cb39bad6297c089005500e60b344d7ae24f2b525558432983f4e2100228c3ca9`, before and after the remote health, process, history, diagnostics, and lifecycle reads.

## Outside this note

This comparison does not compare clocks. A later comparison, with the local core left running, is in `ssh-integrated-session.md`. Windows SSH was not used. The acceptance map is `ssh-r5-acceptance.md`.
