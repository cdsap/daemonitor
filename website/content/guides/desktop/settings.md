# Settings

The **Settings** tab configures appearance, SQLite history retention, the local MCP HTTP server, and application updates. Settings persist to `<appSupportDir>/settings.properties`.

## Available settings

| Setting | Property key | Default | Allowed values / UI control | Effect |
|---|---|---|---|---|
| **Color theme** | `appearance` | `SYSTEM` | `System`, `Light`, `Dark` | Switches Desktop theme immediately and persists preference |
| **History retention** | `retentionDays` | `15` | `1..90` days (UI chips: `7`, `15`, `30`, `60`, `90`) | Updates retention policy, immediately purges expired records from `watcher.db`, and refreshes History |
| **Enable MCP** | `mcpEnabled` | `false` | Toggle switch | Starts or stops the local read-only MCP HTTP server on `127.0.0.1:<mcpPort>/mcp`. When enabled, displays copyable `URL` and `Token` fields |
| **MCP Port** | `mcpPort` | `17333` | `1..65535` (edited in `settings.properties`; no UI input) | Localhost TCP port for the MCP HTTP server |
| **MCP Token** | `mcpToken` | Random 32-byte Base64URL string | Auto-generated on first run (read-only copyable in UI) | Bearer / `X-Daemonitor-MCP-Token` authentication secret |

## Application updates

The **Application updates** section is not persisted in `settings.properties`:

- Automatically checks GitHub Releases on Desktop startup.
- Provides **Check for updates**, **Download Update**, and **Restart and Update** (or **Manual download** when automatic replacement is unavailable).
- Shows `ManagedByAppStore` when built with `-Pdaemonitor.distribution=APP_STORE`.

See [Storage, retention & privacy](../../reference/storage-retention-privacy.md) for file locations across macOS, Linux, and Windows.
