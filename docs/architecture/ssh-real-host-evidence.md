# SSH real-host evidence

Issue #748. Checked against main `30f9ab1`.

## What ran

One local core and an in-process stdio bridge. This is not an SSH login and it is not two machines.

- Package `remote` does not import SQLite, the process store, or a signal API. Browsing uses HTTP GET.
- A canceled bridge read returns. The core keeps its host, instance, and storage identity, and a later local health read still succeeds.
- Process event and instance counts stay unchanged across allowlisted reads and a rejected mutation. The local collector can still write its own samples on its cadence.
- An illegal SSH alias is rejected before `ssh` starts. The argv keeps `BatchMode=yes` and `StrictHostKeyChecking=yes`.
- Oversized, malformed, and wrong-version frames fail. A body over 1 MiB is truncated and the discarded tail is not returned.
- A canceled frame client does not write a second request. An unbound frame client cannot control local processes.
- After the bridge disconnects, a second bridge reads the same host, instance, and storage identity. The disconnected transport does not return another response. A lifecycle body whose timestamps are far from this process is forwarded unchanged. That pass-through is not a comparison of two hosts' clocks.

## What did not run

A macOS OpenSSH client reading a Linux core is recorded in `ssh-macos-linux.md`. That guest is a Lima virtual machine, not a container and not an in-process pipe. The same path string and overlapping PID 1 from that session are in `ssh-two-host-paths.md`. A later session from `527d1dd`, with the local core left running, a rejected POST, and a two-hour guest clock step, is in `ssh-integrated-session.md`. A same-machine `sshd` covers an unknown host key, a changed host key, and an authentication failure. That run is in `ssh-host-key.md` and is not a second host. Linux-to-macOS and Windows SSH were not run.

A remote command now reads health before browsing. A core whose `version` is present and different from the client is rejected, and the process list is not published. A core whose host, instance, or storage identity changes during that connection is rejected the same way. A health body that omits `version` is not treated as a mismatch. This check is in the client tests. It is not a second live host. The acceptance map is `ssh-r5-acceptance.md`.
