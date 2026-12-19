# Daemonitor for Mac support

Open Live and start a build on this Mac. Short builds can finish between samples. Select a process to inspect its metrics.

**Heap shows n/a** — Connect the JVM performance folder in Settings → Data Sources and start a fresh G1 daemon. An existing process may no longer have a readable counter file. Parallel GC supports collection and metaspace readings only. Resident memory includes memory outside the heap.

**No Gradle history** — Connect the daemon folder inside your Gradle user home, usually ~/.gradle/daemon. Run a build and select the matching daemon. Different Gradle homes can have separate logs.

**Report a problem** — [Open a GitHub issue](https://github.com/cdsap/daemonitor/issues) with your app build, macOS version, build tool and steps to reproduce. Issues are public. Remove personal paths, project names, arguments, logs and secrets.

[Read the Mac App Store privacy policy](mac-app-store-privacy.md).
