# SSH host key and authentication

Issue #786. Client: OpenSSH_10.0p2, LibreSSL 3.3.6. Server: a same-machine `sshd` bound to 127.0.0.1 on a test port, not port 22.

This is not a macOS-to-Linux session. Issue #784 remains that separate session. Windows SSH is not part of this run.

## Live test

`TestLiveSSHDRejectsUnknownChangedKeyAndAuthFailure` starts `sshd` as the current user and calls `DialSSH`. OpenSSH reads the account home from the passwd entry, so the test's `ssh` on `PATH` adds `-F` for a temporary config. The invocation log is the argv `DialSSH` built. That argv stays:

```text
ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no -o ClearAllForwardings=yes -- <alias> daemonitor-cored remote-bridge
```

Each case recorded one `ssh` process. None of the stderr contained a private key. The account `known_hosts` file was unchanged.

Recorded client stderr:

- Unknown key: `No ED25519 host key is known for [127.0.0.1]:<port> and you have requested strict checking. Host key verification failed.` The temporary `known_hosts` stayed empty.
- Changed key: `WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!` and `Host key verification failed.` The temporary `known_hosts` line was unchanged.
- Authentication: `Permission denied (publickey).` There was no password prompt. The argv still contained `BatchMode=yes` and `StrictHostKeyChecking=yes`.

`DialSSH` does not retry a host-key or authentication failure, and it does not switch to `StrictHostKeyChecking=no`.
