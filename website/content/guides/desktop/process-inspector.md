# Process inspector

Selecting a process in the [Live Monitor](live-monitor.md) opens its details in the right-hand split panel, divided vertically into **Process detail** (top) and **Daemon log** (bottom).

If a selected process exits while inspected, the panel retains its last known snapshot and displays a `● Process ended` banner rather than clearing immediately.

## Lifecycle and diagnostics

Use the start time alongside the PID to distinguish a restarted process from its predecessor. Gaps in the timeline mean observations are missing. The last sample alone cannot establish an exit time.

Open **Diagnostics** to see the evidence for a finding, including memory and host CPU context when available. An insufficient-data result means the rule could not reach a conclusion.

## Process detail sections

The inspector adapts its visible fields based on whether the selected process is a **JVM process** (Gradle or Kotlin Toolchain) or a **native Xcode process** (`XCODE_BUILD`, `XCODE_BUILD_SERVICE`, `XCODE_COMPILER`, `XCODE_TOOL`):

| Section | JVM processes | Native Xcode processes |
|---|---|---|
| **Child processes** | Direct live children (`parentPid == pid`) with type, PID, RSS, CPU, status, project/workdir, heap, GC | Direct live children with type, PID, RSS, CPU, status, project/workdir |
| **Memory** | RSS, Physical footprint (if available), Virtual memory, Swap, Heap used, Heap committed, Heap limit (`-Xmx`), Heap max (runtime) | RSS, Physical footprint, Virtual memory, Swap |
| **CPU** | CPU %, Active processors | CPU % |
| **JVM** | Java version & vendor, Java runtime, Java VM & version, OS & arch, GC name, Metaspace used & committed | Not shown |
| **GC** | Young GC count & time (ms), `YGCT`, `FGCT`, `CGCT`, `GCT` (s), Old GC count & time (ms) | Not shown |
| **I/O** | Disk read/write (if available), Logical read/write, Read/write operations, Minor & major page faults | Disk read/write, Read/write operations, Minor & major page faults |
| **Process** | Threads, Open file descriptors, Context switches (voluntary/involuntary), Uptime, Working dir, Redacted command line | Threads, Open file descriptors, Context switches, Uptime, Working dir, Redacted command line |

Unavailable values render as `—` and should never be interpreted as zero.

## Daemon log panel

The bottom card tails up to **100 redacted lines** (`logTailLines = 100`) with automatic scrolling for Gradle daemons whose `.out.log` file is discovered under `<GRADLE_USER_HOME>/daemon/<version>/daemon-<pid>.out.log`.

Non-daemon processes (workers, wrappers, Kotlin Toolchain CLIs, Xcode processes) display `"No daemon log was found for this process."`.
