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
