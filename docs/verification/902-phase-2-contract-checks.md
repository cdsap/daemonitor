# Phase 2 · Checks linking the metric and capability designs

17 December 2026 · macOS arm64 · checkout 4c1221c, runtime e247276

This is baseline evidence for [#903](../architecture/903-metric-contract.md) and [#904](../architecture/904-capability-providers.md). The proposed states and provider interfaces have no production implementation yet. The checks below distinguish observed behavior from acceptance requirements.

## One input, two GC results

I used a temporary Go test overlay in the external heap test package. It called `NewProber().SampleFor` with PID 42 and start time 1000, with tool lookup and execution replaced by the repository fixtures. Both paths consumed the same `jstatGCFixture`. The first also returned `jcmdHeapInfoFixture` for jcmd. No live attach was involved.

| Probe path | Young | Legacy old | Explicit full | Concurrent | Total |
| --- | ---: | ---: | ---: | ---: | ---: |
| Observed jcmd with jstat supplement | 8 | 2 | null | null | null |
| Observed jstat alone | 8 | 2 | 2 | 3 | null |
| Required normalized meaning for either | 8 | 2 | 2 | 3 | unavailable |

The full and legacy old values both refer to FGC. Counting both would duplicate events. The input supplies GCT of 7.035 seconds, which cannot establish an event count. The existing supplement test checks durations. That test passed while the count discrepancy remained. Add per-field count assertions in the eventual implementation.

## Boundary cases for downstream designs

| Scenario | Expected decision | Downstream consequence |
| --- | --- | --- |
| Store denies external tool execution, selected counters readable | Reject tool invocation. Evaluate the independently allowed reader. | #905 accepts only authorized readings. A blocked tool alone cannot explain all missing metrics. |
| File access revoked while a sample is in flight | Stop new reads, discard results from the previous grant and invalidate current values from that source. | #905 keeps prior retained rows under retention policy. No new zero or deletion of unrelated OS samples. |
| Same PID and start on two hosts, one SSH core restarts | Partition by host first. Invalidate that connection on identity change. | #906 requires revalidation. The local session continues. |
| Native Xcode worker has RSS and no JVM | JVM counters are unsupported. Skip JVM probes and folder requests. | #907 verifies that OS values survive and that CLI compatibility holds. |
| Source repeats an old snapshot across reconnect | Check source age and stream progress. Receipt alone cannot make a sample fresh. | #905 and #906 must agree on expiry and reject duplicate writes. |

## Existing checks run

Six focused Go tests passed across heap, poll, distribution and remote. 29 Kotlin tests passed with zero skips across policy, folder access, parsing, session identity and MCP HTTP. The Kotlin HTTP suite exercises request handling. CapabilityPolicyTest does not assert the local HTTP exception separately. Add an explicit channel-by-transport test.

From the repository root with Go 1.27.5 and JDK 21, use the following commands in Bash.

```bash
(cd cored && go test -count=1 ./internal/{heap,poll,distribution,remote} \
  -run '^Test(ParseJstatGC|ProberSupplementsJcmdHeapSampleWithJstatGCTimes|StoreCollectorKeepsOSMetricsWithoutStartingJVMWorkers|StoreBackendEntryPointsRejectBeforeSideEffects|ChannelContract|FrameTransportRejectsMutationsBeforeAWrite)$')
./gradlew --offline :core:test --tests '*CapabilityPolicyTest' --tests '*GradleDaemonHomeAccessTest' \
  :core-ipc:test --tests '*GoCoreSnapshotParserTest' --tests '*RemoteHealthSessionTest' \
  :test --tests '*DaemonitorMcpHttpServerTest'
```

These commands run the existing tests only. For the temporary observation, duplicate the fake runner in TestProberSupplementsJcmdHeapSampleWithJstatGCTimes, repeat with jcmd absent from LookPath, and inspect the five fields in the table before serialization. The isolated test suite excludes the [mixed Bazel baseline failure](902-phase-1-architecture-audit.md). No installed Store, cross-platform, or end-to-end persistence claim follows from these results.
