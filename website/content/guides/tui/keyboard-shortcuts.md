# Keyboard shortcuts

All keyboard shortcuts below are verified against `cored/internal/tui/model.go`.

## Main process table

| Key | Action | Context |
|---|---|---|
| `Up` / `k` | Move selection up | Process table |
| `Down` / `j` | Move selection down | Process table |
| `Home` / `g` | Jump to first row | Process table |
| `End` / `G` | Jump to last row | Process table |
| `Enter` | Open Process Details view for selected process | Process table |
| `v` | Toggle Flat / Grouped-by-parent view | Process table |
| `z` | Collapse / expand selected build-system section | Process table |
| `Z` | Collapse / expand all build-system sections | Process table |
| `Left` / `h` | Collapse selected group root | Process table (Grouped mode) |
| `Right` / `l` | Expand selected group root | Process table (Grouped mode) |
| `E` | Expand all `GRADLE_DAEMON` groups | Process table (Grouped mode) |
| `C` | Collapse all `GRADLE_DAEMON` groups | Process table (Grouped mode) |
| `s` | Cycle sort column (`RSS`, `FOOTPRINT`, `CPU`, `PID`, `TYPE`, `UPTIME`, `PROJECT`, plus `HEAP`, `CMT`, `XMX` when JVM processes exist) | Process table |
| `S` | Reverse sort direction (`desc` ↔ `asc`) | Process table |
| `Space` | Pause / resume polling | Process table |
| `r` | Force immediate refresh | Process table |
| `x` | Prompt to terminate selected process | Process table |
| `X` | Prompt to terminate all currently listed processes | Process table |
| `?` | Toggle inline help panel | Process table |
| `q` / `Ctrl+C` | Quit TUI | Process table |

## Kill confirmation prompt

| Key | Action | Context |
|---|---|---|
| `y` / `Y` | Confirm termination request | Kill confirmation |
| `Ctrl+C` | Quit TUI | Kill confirmation |
| Any other key | Cancel termination (`Kill cancelled.`) | Kill confirmation |

## Process details view

| Key | Action | Context |
|---|---|---|
| `Esc` | Close Process Details and return to table | Process details |
| `Up` / `k` | Scroll active pane up 1 line | Process details |
| `Down` / `j` | Scroll active pane down 1 line | Process details |
| `PgUp` / `Ctrl+U` | Page up active pane | Process details |
| `PgDown` / `Ctrl+D` | Page down active pane | Process details |
| `Home` / `g` | Jump to top of active pane | Process details |
| `End` / `G` | Jump to bottom of active pane | Process details |
| `Tab` / `Right` / `l` | Focus next pane (when width `>= 120`) | Process details |
| `Shift+Tab` / `Left` / `h` | Focus previous pane (when width `>= 120`) | Process details |
| `Shift+Left` / `Ctrl+Left` | Scroll `GRADLE LOG` pane left by 8 columns | Process details (`GRADLE LOG` focused) |
| `Shift+Right` / `Ctrl+Right` | Scroll `GRADLE LOG` pane right by 8 columns | Process details (`GRADLE LOG` focused) |
| `r` | Refresh details data | Process details |
| `q` / `Ctrl+C` | Quit TUI | Process details |
