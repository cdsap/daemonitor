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

## Phase 2.1 field-level test specifications

These are proposed regression specifications for #903, not implemented behavior or additional test results. Use fixed tool output and fake source/receiver clocks. Assert a literal expected value, unit, state and family provenance at each boundary before comparing consumers. Two nulls must never satisfy a required nonzero count. Unavailable fields have no current value. CLI assertions apply only to fields exposed by the existing format; freeze its intentional omissions as well.

| Input | Independent expected result |
| --- | --- |
| Existing `jstatGCFixture` with jcmd available, then with jcmd lookup missing | Both paths must yield young/full/concurrent counts 8/2/3 events, old alias 2, durations 1.234/2.345/3.456/7.035 seconds, legacy young/old times 1234/2345 ms and missing total event count. GC source is jstat for both. Current jcmd fixture heap is 35/256 MiB, jstat heap is 34/256 MiB; do not assert heap parity for these different inputs. Heap and GC retain separate acquisition times. |
| All `YGC FGC CGC YGCT FGCT CGCT GCT` tokens explicitly zero; used heap 0 KiB, committed 1024 KiB | All seven GC fields are available zero; old alias and legacy millisecond aliases are available zero. Heap is available 0/1 MiB. Total event count remains missing because no total count was reported. Repeat each probe route. |
| Omit CGC and CGCT columns from the zero fixture | Concurrent count/time are missing, not available zero; other explicit zeros survive. Missing counts cannot be reconstructed from GCT. |
| `S0U/S1U/EU/OU = 0/1024/2048/5120`, capacities `1024/1024/4096/10240`, MU/MC `3072/4096` KiB | Heap 8/16 MiB and metaspace 3/4 MiB. Pool E retains used 2048 and committed 4096 with reported unit KB. Remove OU: used aggregate is unavailable while independently complete committed remains 16 MiB. Removing a whole required heap component must never become zero. |
| Pool used explicitly 0, committed 512, maximum absent, peak 256 KiB | Available used zero and committed 512 KiB; peak 256 KiB; missing maximum. Preserve peak separately from maximum. A missing pool list is unknown/missing according to source evidence, not an available empty zero-use heap. |
| Successful heap followed by timed-out GC supplement; separate fresh GC 9 with failed heap | First observation retains heap with failed GC. Second retains young count 9 with failed heap. Neither family inherits the other's timestamp or success flag. |
| No grant; refused/revoked grant; authorized but absent input; malformed input; unsupported collector layout | Respectively permission_required, permission_denied, missing, failed and unsupported. No numeric fallback to zero. An unsupported JVM collector still allows OS CPU/RSS; a policy-blocked attach remains blocked after a folder grant. |
| Native Xcode compiler: resident bytes 104857600, normalized CPU 0%, valid baseline | RSS 100 MiB and CPU available zero. Every JVM family unsupported, no JVM probe scheduled. First CPU sample without a baseline is unknown even if a legacy field defaults to zero. |
| CPU delta 2 seconds over 1 second, 8 logical CPUs; RSS 536870912 bytes | CPU 25%, cores used 2, RSS 512 MiB; no inferred heap. Missing OS access yields an unavailable contract value even where legacy RSS still projects zero. |
| Heap M=980000, GC M=995000, source S=1000000, both budgets 30000 ms, receipt monotonic R=5000 | Heap deadline 15000 and GC deadline 30000 on the receiver clock. Heap available at 14999 and stale at 15000; GC still available. Receiver wall-clock jumps change neither. Replaying the same heap at 14000 must not extend 15000. A measurement after S or source clock rollback cannot establish fresh data. |
| Host A and B each PID 42/start 1000; then A PID 42/start 2000; then owner/collector restart | Keep A and B separate. Reject A's start-1000 observations for start-2000; no cross-incarnation delta. Reject delayed old-epoch frames and reset deltas on collector change. Unknown start permits source-only display, never enrichment by PID alone. |
| Fresh jstat heap versus expired jcmd heap; fresh jcmd heap missing max and jstat reporting a candidate max | Select the fresh heap in the first case. Preserve the selected jcmd heap's maximum gap in the second; no mixed tuple. Configured Xmx and RSS never backfill measured maximum. |

For Phase 3, extend `TestProberSupplementsJcmdHeapSampleWithJstatGCTimes` and `TestParseJstatGC` with explicit count assertions rather than a duration-only parity assertion. Exercise the resulting sample through poll, `model.Process` JSON, `GoCoreSnapshotParserTest`, the Kotlin domain model and render exports. Test null, omitted and available-zero fields separately. Add fake-clock and identity tests at the selection boundary once that owner exists. Keep legacy JSON/NDJSON, process/history CSV and text outputs as format-specific golden expectations. This phase deliberately leaves existing tests unchanged because production behavior remains unchanged; the specifications above identify the desired regressions without blessing today's omissions.

### Focused baseline validation for #903

On 17 December 2026, the following existing tests passed across all four Go packages from `cored`. This validates the inspected baseline only, not the proposed contract. No runtime or executable test changes were made, and the full repository suite was not run for this documentation change.

```sh
go test -count=1 ./internal/heap ./internal/model ./internal/poll ./internal/render \
  -run '^(TestParseJstatGC|TestProberSupplementsJcmdHeapSampleWithJstatGCTimes|TestSnapshotTelemetryJSONContract|TestIndependentJVMToolCadencesAndMeasurementTimes|TestStoreCollectorKeepsOSMetricsWithoutStartingJVMWorkers|TestStructuredProcessExportsIncludeExtendedMetrics|TestJSONUnknownJVMMeasurementTimesStayNull|TestHeapTextFormatsLiveAndUnavailableValues|TestGCTimeTextFormatsSecondsAndUnavailableValues|TestWriteProcessesPlainNativeXcodeOmitsJVMColumns|TestWriteProcessesDetailedPlainOmitsJVMFieldsForXcode)$'
```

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
