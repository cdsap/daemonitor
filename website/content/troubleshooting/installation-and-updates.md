# Troubleshooting: Installation and updates

## Homebrew (`daemonitor-cli`)

- **Homebrew 7+ tap trust prompt**: Run `brew trust cdsap/tap` before `brew install daemonitor-cli`.
- **Command not found after install**: Ensure Homebrew's `bin` directory (`/opt/homebrew/bin` on Apple Silicon macOS, `/usr/local/bin` on Intel macOS, or Linuxbrew's `bin`) is on your `PATH`.
- **`daemonitor-cored` not found when using standalone `.zip` archives**: Keep `daemonitor-cli` and `daemonitor-cored` in the same directory or both on `PATH` so auto-start can locate `daemonitor-cored`.

## Desktop application updates

- **Updates disabled (`ManagedByAppStore`)**: Builds packaged with `-Pdaemonitor.distribution=APP_STORE` delegate updates to the App Store.
- **Offline or firewall-restricted environments**: Startup update checks to GitHub Releases fail silently; Daemonitor continues monitoring locally without interruption.
- **Verifying downloads**: Compare your downloaded installer or CLI archive against `checksums.txt` or the corresponding `.sha256` sidecar file attached to each release on [GitHub Releases](https://github.com/cdsap/daemonitor/releases).

## Resetting local state

If you need a clean local database or settings file:

1. Quit the Desktop app and stop `daemonitor-cored`.
2. Remove `watcher.db` (and any `-wal`/`-shm` files) or `settings.properties` from `<appSupportDir>` (see [Storage, retention & privacy](../reference/storage-retention-privacy.md)).
3. Restart Daemonitor; it recreates the schema automatically.
