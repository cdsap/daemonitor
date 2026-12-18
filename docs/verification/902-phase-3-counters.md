# Phase 3 · G1 GC and metaspace

December 17, 2026. Repeat the [Gradle heap experiment](902-phase-3-gradle-heap.md) with the extended reader, and run `/usr/bin/python3 scripts/heap-spike/test_counters.py` for synthetic absent, zero and 42 invocation counters. All three synthetic checks passed.

The offline Gradle task records Metaspace pool usage, all GC MXBeans and the G1 Young Generation plus G1 Old Generation subset. The unrestricted control compares the subset with collector slots 0 and 1, and all beans with slots 0 through 2. Convert ticks to milliseconds using the JVM high-resolution timer frequency. Each row includes all 40 samples, including the first.

| Temurin | Exact young + old counts | Max young + old time error | Exact three-slot vs all-bean counts | Max three-slot time error | Max metaspace error |
| --- | --- | --- | --- | --- | --- |
| 17.0.20 | 40/40 | 1.791 ms | 0/40 | 20.434 ms | 202456 bytes |
| 21.0.12 | 40/40 | 1.251 ms | 40/40 | 1.752 ms | 80496 bytes |
| 25.0.4 | 40/40 | 1.781 ms | 40/40 | 1.978 ms | 78704 bytes |

All three JVMs exposed slot 2. On JDK 17 the MXBean total matched young plus old alone. On JDK 21 and 25 the additional counter accounted for the difference seen in the initial two-slot pilot. Keep concurrent activity separate from young and old collection metrics. A single three-slot sum breaks parity on 17. Time comparisons are cumulative and include MXBean integer millisecond rounding and sampling skew. These results establish no release tolerance.

The disabled JDK 21 control had no readable samples in 40 ticks. Six ungranted sandbox probes were denied. This run establishes unrestricted measurement behavior only. Validate with a scoped grant, collector identity checks, other collectors and workloads before shipping.

## Internal build 10

Repeat with PROBE_PARALLEL=1 for Parallel GC. In the final parser comparison, G1 used heap passed 39/40 on each JDK. Parallel GC passed 35/40 on 17, 37/40 on 21 and 0/40 on 25. Its young and full counts matched all 120 pairs, as did G1's. Maximum absolute metaspace difference across both runs was 598432 bytes. The unrestricted harness reports raw heap for comparison. The Store bridge explicitly suppresses Parallel heap because counters can remain frozen between collections.

The Store host enriches live local process rows after checking PID, UID, process start and file identity constraints. It uses one read-only folder bookmark. No helper pairing or new storage writer is involved. GCT stays unavailable and compact rows show YGCT. Local control builds exercised Gradle, Bazel and the Kotlin compiler daemon. Installed TestFlight coverage remains a separate check.

On a clean TestFlight launch open Settings → Data Sources → Enable JVM monitoring. Select only the displayed hsperfdata folder. Start a Gradle build with Kotlin and a Bazel server, inspect heap and the JVM tab, quit, reopen and start a new build. Check that only G1 reports heap. Disconnect and confirm the next poll clears the extra data without changing Gradle logs. Repeat after reboot and upgrade before release.
