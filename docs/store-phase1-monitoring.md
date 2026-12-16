# Phase 1 monitoring comparison

2026-12-16 · macOS 26.2 arm64 · [#884](https://github.com/cdsap/daemonitor/issues/884)

**Decision** — Continue internal testing. Basic process discovery works on this development Mac.
Keep the Store policy unchanged until individual features pass their own checks.

## Method

TestFlight 1.5.1 (4) launched its own daemonitor-cored. Verified the installed bundle
with codesign --deep --strict, the host sandbox entitlement, helper sandbox and inheritance
entitlements, parent PID, socket owner and matching APP_STORE health PID. Persistence
reported ready. SQLite loaded from the signed Frameworks directory.
The comparison used a separate DIRECT 1.5.1 Go collector built from the same source
tree at 6f30ed9, with its own temporary database and socket. This tests the collectors,
not two desktop interfaces. The DIRECT collector performs normal local monitoring,
including JVM probes, so use a development machine with permitted workloads.

Run from the repository root with the TestFlight app open. Use the socket shown by
lsof -a -p HELPER_PID -U for the child of the TestFlight app.

```sh
(cd cored && go build -o ../build/direct-probe ./cmd/daemonitor-cored)
python3 scripts/store-monitor-probe.py "$STORE_SOCKET" build/direct-probe --seconds 45
```

Start workloads in another terminal during the observation window. The probe counts
distinct snapshots, matches PID and start time, and prints local numeric labels plus
field presence. No command arguments, working directories or project paths are printed.
A positive flag means at least one observation. Gone means absent at the last poll.
The two collectors poll independently. Counts can differ.

## Observations

The 44-second comparison saw the same 10 process IDs and roles in both channels.
A second 35-second run overlapped a Gradle Java build, Swift compilation and a longer
Bazel C++ build. All completed. Counts below refer to this second run.

| Observed role | Store / direct polls | Positive CPU and RSS | Project path |
|---|---|---|---|
| Gradle 9.6.1 single-use daemon, offline clean build | 6 / 7 | Both | Neither |
| Swift compiler via Command Line Tools, swiftc -O -c | 3 / 2 | Both | Neither |
| Bazel 9.3.3 batch server | 9 / 8 | Both | Both |
| Busy Bazel action, genrule invoking clang++ under darwin-sandbox | 7 / 6 | Both | Neither |

Both channels returned nonempty working directories and command lines for these roles.
All four disappeared after completion. A single-poll Bazel action had RSS and no CPU
sample in either channel. Missing CPU must remain distinct from measured zero.
Presence does not establish path accuracy, numerical parity or correct owner attribution.

## Remaining gates

- Verify project ownership through parent relationships and user-granted log access.
- Run a full Xcode project on a Mac with Xcode installed. This host only had Command Line Tools.
- Check PID reuse, sandbox denial logs, persisted history after relaunch and a clean Mac without a system JDK.
- Assess optional heap diagnostics, MCP, SSH, external commands, termination and background relaunch independently.
  These runs did not exercise or enable those capabilities.

## Build 5 internal test plan

Build 5 keeps the signed helper responsible for process samples. The desktop app owns
the read-only Gradle bookmark and correlates logs from active daemons into the shared
history database. It does not import every historical log in the folder. Disconnecting
removes the saved grant and stops new reads. Saved builds follow the retention setting.

1. In Live, cancel the picker once and confirm polling continues. Choose **Choose Gradle
   daemon folder** and use Command-Shift-G to select `~/.gradle/daemon` or the equivalent
   daemon directory for a custom Gradle user home. No access to the parent is needed.
2. Run a Gradle build spanning several polls. Check the daemon's project while busy,
   then check History after completion. Quit and reopen. Verify the folder is restored
   and history survives. Disconnect logs and reopen to verify the grant is forgotten.
3. Compile a Bazel native action and check that its workspace matches the current server.
   Check Xcode with two projects. A standalone Swift compiler with no verified xcodebuild
   ancestor deliberately has no inferred workspace.
4. In Settings, opt into MCP. Check the displayed loopback endpoint with an authorized
   client and verify an unauthenticated request gets 401. Disable it and check that
   the listener stops. Keep the token private. Stdio remains restricted.
5. Click **Monitor while minimized** and run another build. Restore the window and check
   the timeline and History. Closing the app still stops collection. No login item or
   background relaunch is installed.

Local checks used the packaged JNI bridge with no grant, a real 9.6.1 log for parsing,
and an automated history test with a temporary database. During a Bazel genrule the
updated DIRECT collector attributed three of three observed actions, compared with
zero of three on TestFlight build 4. Build 4's helper also continued persisting samples
after minimization. These checks do not establish build 5 TestFlight behavior.

### After build 5

The optional Gradle picker moved to **Settings → Data Sources**. Live monitoring
starts without a prompt. Previously saved access is restored even when Settings
is never opened. Use **Disconnect logs** to stop future reads.

Data Sources shows live process counts for Gradle, Bazel, Xcode and Amper (Kotlin
Toolchain) on the selected host. A zero count means no matching processes appeared
in the current snapshot. An unavailable monitor has a separate state. Counts use
the collector's build system classification, so an unclassified Kotlin daemon does
not count as an Amper build. Only the Store Gradle log reader needs a folder grant.
