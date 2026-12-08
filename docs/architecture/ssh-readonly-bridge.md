# SSH read-only bridge

Issue #745. Checked against main `a3de14d`, which already has connection identity from #756.

## Decision

Use a fixed OpenSSH stdio command, not Unix-socket forwarding.

The core IPC API includes mutation routes. Forwarding the socket would give a remote client those routes. The remote process must be `daemonitor-cored remote-bridge`, started by an explicit SSH command. The bridge allowlist is the security boundary. The local client is not.

Socket forwarding remains unsuitable as the supported remote mode. It can still be used as a private connectivity experiment. It is not the read-only contract.

## Command

The client builds an argument vector and does not invoke a shell:

```text
ssh
  -o BatchMode=yes
  -o StrictHostKeyChecking=yes
  -o UpdateHostKeys=no
  -o ForwardAgent=no
  -o ClearAllForwardings=yes
  --
  <alias>
  daemonitor-cored
  remote-bridge
```

`BatchMode` refuses a password prompt. `StrictHostKeyChecking=yes` rejects unknown and changed host keys. Agent forwarding and extra port forwards are off. The alias is one OpenSSH config host token: letters, digits, `.`, `_`, `@`, `:`, and `-`, not starting with `-`. Metacharacters are rejected before SSH runs.

The remote snapshot client uses the same 3 second bound as a local read. A read that misses that bound fails, and the late bytes are not returned as the next request.

The remote command is the fixed pair `daemonitor-cored remote-bridge`. Nothing from the alias is concatenated into that command.

On the remote machine the bridge reads stdin and writes stdout. It dials the local core socket, pins that core's identity, and then forwards only allowlisted GETs. Closing the SSH session ends the bridge process. It does not stop the core. A core that does not publish identity is refused.

## Frames

One JSON object per line, schema version 1.

A request has `version`, `id`, `method`, and `path`. `path` is an origin-form path plus an optional query. The bridge rejects another scheme, a host, a fragment, percent-encoding, `\`, and `.` or `..` segments.

Only `GET` is allowed. The path must be one of:

- `/v1/health`
- `/v1/capabilities`
- `/v1/host`
- `/v1/processes`
- `/v1/processes/history`
- `/v1/processes/jvm-flags`
- `/v1/events`
- `/v1/lifecycle`
- `/v1/diagnostics`
- `/v1/daemon-logs`
- `/v1/daemon-logs/<pid>/tail`
- `/v1/builds`
- `/v1/sessions`
- `/v1/sessions/<id>`

Session open and close, observation-session routes, and any other path are rejected on the bridge. A `limit` query, when present, must be from 1 to 5000. Frames are at most 1 MiB. The response body is truncated to that budget and the response says `truncated` when that happens.

## What this change does not prove

This change does not open a live SSH session from macOS to Linux. The checks that can run in one process, and the gaps that still need two real hosts, are recorded in `ssh-real-host-evidence.md`. Windows SSH stays out of scope. The bridge does not install, start, or stop a remote core, and it does not listen on a public port.

Unknown host keys, changed host keys, and BatchMode authentication failure are covered by the same-machine run in `ssh-host-key.md`. That run is not a second host.
