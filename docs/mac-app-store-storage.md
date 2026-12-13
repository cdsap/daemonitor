# Mac App Store storage and IPC

The Kotlin host selects paths using the packaged `BuildInfo` distribution. DIRECT
keeps its existing defaults on every OS. On macOS these are
`~/Library/Application Support/Daemonitor/watcher.db` and the adjacent
`daemonitor-core.sock`. Go CLI/cored and the Gradle plugin keep their DIRECT defaults.

APP_STORE uses `~/Library/Containers/io.github.cdsap.daemonitor/Data` as its
container root. If the JVM's `user.home` or native host's `HOME` already names that
container, it is used without appending a second container path. The bundle ID
matches `macOS.bundleID` in the packaging build. No data is migrated from DIRECT.

| Resource | Path relative to container Data |
| --- | --- |
| Database | `Library/Application Support/Daemonitor/watcher.db` |
| Settings | `Library/Application Support/Daemonitor/settings.properties` |
| Private IPC | `.ipc/c.sock` |

The existing bootstrap passes the selected database and socket explicitly as
`-db` and `-socket` to cored, including when restarting for retention changes.
The helper secures the endpoint directory to 0700 and the socket to 0600. A
stale endpoint from an interrupted helper is recovered by the existing listener.
The container's `.gradle` is the default Gradle home for the Kotlin host; access
to external Gradle homes requires the separate sandbox access policy.

Kotlin checks the absolute endpoint's UTF-8 byte count, including the NUL
terminator, before connecting or starting cored. Go checks it before acquiring
database resources and before listening. Darwin permits at most 104 bytes
including the terminator (103 bytes for the path). Linux uses 108. Windows named
pipes retain their existing behavior. Long and non-ASCII home paths are counted
in bytes, not characters. If the short container endpoint still exceeds the
limit, launch fails with a message to use a shorter home/container path. There
is no fallback to shared `/tmp`, DIRECT storage, or an endpoint outside the
container. Explicit DIRECT endpoints can use a shorter private `-socket` or
`--core-socket` path.

## External clients

The external CLI and Gradle plugin do not automatically discover the App Store
container endpoint. CLI `--socket PATH` and Gradle
`-Pdaemonitor.cored.socket=PATH` can target an existing private endpoint when OS
permissions allow it; the plugin never starts cored. These options do not grant
sandbox file access or an App Group entitlement. No cross-sandbox CLI/plugin
compatibility is promised by this change. Keep DIRECT cored for the existing
external CLI and Gradle workflows. No database should be copied or shared
between the two distributions while either core is running.

## Focused verification

Path tests cover unchanged DIRECT defaults, already-containerized HOME/user.home,
short non-ASCII homes, long ASCII/non-ASCII failures, and the Darwin terminator
boundary. Go endpoint tests enforce the same byte boundary.

The opt-in Kotlin integration test runs a real cored, verifies the handshake and
shared-storage identity, obtains a process snapshot, writes a SQLite sentinel,
kills cored to leave a stale socket, restarts it, and checks persistence and the
new core incarnation. It also checks private directory permissions and that
DIRECT storage was not created. On a macOS development runner:

```sh
./gradlew buildDaemonitorCored
DAEMONITOR_TEST_CORED="$PWD/build/cored/daemonitor-cored" \
DAEMONITOR_TEST_SANDBOX_PROFILE="$PWD/core-ipc/src/test/resources/container-core.sb" \
./gradlew :core:test --tests '*AppDirectoriesTest' \
  :core-ipc:test --tests '*ContainerCoreIntegrationTest' --tests '*GoCoreBootstrapTest'
(cd cored && go test ./internal/ipc ./internal/paths ./internal/runtimeconfig)
```

The profile confines the Go child's writes and Unix IPC to the temporary test
container; it allows reads needed for runtime/collector initialization. The
Kotlin test process is outside that profile. This validates storage/IPC under a
local Seatbelt policy, not App Store signing, inherited entitlements, the
sandboxed packaged JVM/SQLite JNI loader, or external process visibility. The
signed bundle and clean-Mac gates in `mac-app-store-runtime-assessment.md` still
apply. The test skips unless `DAEMONITOR_TEST_CORED` is set and macOS is available.
