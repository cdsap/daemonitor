# Phase 3 · Gradle heap control

On 2026-12-17, macOS 26.2 arm64, base 9fdb71f, Gradle 9.6.1, G1, 512 MiB max heap.
One single-use daemon per run. Each offline Java build compiled a fixture and then ran an allocation task in the daemon. The task retained another 3 MiB per tick, cleared references and requested GC every ten ticks, and waited 350 ms before sampling for the first 20 ticks and 30 ms for the last 20.

| Temurin | Readable outside sandbox | Within tolerance (350 ms / 30 ms) | Max absolute error | Sandbox denied without grant |
| --- | --- | --- | --- | --- |
| 17.0.20 | 40/40 | 19/20 · 20/20 | 8 MiB | 2/2 |
| 21.0.12 | 40/40 | 19/20 · 20/20 | 4 MiB | 2/2 |
| 25.0.4 | 40/40 | 19/20 · 20/20 | 4 MiB | 2/2 |
| 21.0.12 with PerfDisableSharedMem | 0/40 | No pairs | — | No file to open |

The unrestricted reader met the [proposed accuracy threshold](../architecture/908-consolidation-decision.md) on this workload. On each JDK, 97.5% of pairs fell within the larger of 2 MiB or 5% of MemoryMXBean heap used. All three misses were overestimates on tick zero. We retained them. The daemon waits for acknowledgement after writing its reference, but the file handoff and reader launch introduce skew and other JVM threads can allocate. The cause remains open.

The ad hoc signed reader used the Store entitlement file and attempted the same fixture PID at ticks 0 and 20. All six opens returned EPERM. Disabled sharing yielded missing data throughout. No user grant was requested. **Store coverage after consent remains unmeasured.**

## Reproduce

Use absolute paths to the Gradle executable and JDK homes on macOS with command line tools. The first JDK also runs the negative control.

```sh
/usr/bin/python3 scripts/heap-spike/gradle.py "$GRADLE" "$JDK21" "$JDK17" "$JDK25" > results.jsonl
/usr/bin/python3 scripts/heap-spike/summarize.py < results.jsonl
```

Next, repeat with a scoped folder grant across relaunch in a signed installed app. Check first-sample skew and exercise long-lived daemons, TestKit, Kotlin, Amper and JVM Bazel separately. This fixture measures heap only. GC, metaspace, process identity under PID reuse and other collectors remain open.
