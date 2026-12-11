# SSH connections

Use an SSH alias to monitor build processes on a remote machine from the Daemonitor desktop app, CLI, or Terminal UI. The client connects to an already running `daemonitor-cored` through a read-only SSH bridge.

## Prepare the remote host

1. [Install Daemonitor](../getting-started/installation.md) on the remote machine. Make sure `daemonitor-cored` is on the SSH account's non-interactive `PATH`.
2. Start `daemonitor-cored` on the remote machine using the default socket and database paths for that account. If you also installed the CLI there, run `daemonitor-cli --no-autostart health` under the SSH account to check that the core is reachable.

## Configure your SSH alias

Add an entry to `~/.ssh/config` on the client machine. Replace the hostname and user with your own values.

```sshconfig
Host build-linux
    HostName build.example.com
    User builduser
```

Verify the server's host key fingerprint with your host administrator before accepting it with `ssh build-linux`. Daemonitor requires a trusted host key and authentication without prompts. If your key has a passphrase, load it into your local SSH agent before connecting.

Check that batch-mode SSH works and can find the core binary. This command should print its path.

```bash
ssh -o BatchMode=yes -o StrictHostKeyChecking=yes build-linux 'command -v daemonitor-cored'
```

## Connect from Daemonitor

In the **desktop app**, open **Connections**, enter `build-linux` in **SSH alias**, and click **Add**. Open **Live** and select the alias in the host selector. Select **This machine** to return to local monitoring.

In the **CLI**, pass the alias with `--host`. Start with `health` to verify the bridge can reach the remote core.

```bash
daemonitor-cli --host build-linux health
daemonitor-cli --host build-linux ps
daemonitor-cli --host build-linux history --since 30m
```

For the **Terminal UI**, run `daemonitor-cli --host build-linux top` from an interactive terminal. Use `--host` for SSH connections and `--socket` for local IPC connections. Remote connections support read-only monitoring. Run observation sessions or process-control actions locally on the machine where they apply. See the [CLI commands reference](../reference/cli-commands.md) for command options.

## Troubleshoot connections

- **Host key verification failed.** Verify the fingerprint for the configured host and port. If the key changed, confirm the rotation with the host administrator before updating `known_hosts`.
- **Permission denied.** Check the SSH username and verify that batch-mode SSH can use an authorized key.
- **Connection refused or timed out.** Check the alias's hostname and port, then verify that the SSH service is reachable from the client.
- **`daemonitor-cored` not found.** Run the batch-mode check above and verify that the binary is on the account's non-interactive `PATH`.
- **SSH works but `health` fails.** Run `daemonitor-cli --no-autostart health` on the remote machine under the same account. Check that the core is running and using the default socket and database paths.
