# 1.4.1 matched collector benchmarks

Status: **incomplete; no release overhead budget established**.

This continues [the completed benchmark initiative #398](https://github.com/cdsap/daemonitor/issues/398)
using [existing self telemetry](collector-self-telemetry.md). It does not change
collection defaults, add instrumentation, or benchmark retired JVM headless code.
Tracking: [#737](https://github.com/cdsap/daemonitor/issues/737).

## Reproduction

Use a dedicated native host, with unrelated collectors and Desktop instances
stopped. Keep power mode, background activity, JDK, fixture revision, build flags,
cache policy and worker counts constant. Record these in `hardware` and `workload`.
Do not put secrets in commands or configuration. Review logs before publishing;
build output and Desktop logs can contain project paths and other private data.

Build the native binaries once, outside timed runs:

```sh
cd cored
go build -o /tmp/dmbench-cored ./cmd/daemonitor-cored
go build -o /tmp/dmbench-cli ./cmd/daemonitor-cli
cd ..
python3 -m unittest discover -s cored/scripts -p test_collector_benchmark.py -v
```

Create a configuration file, replacing paths and hardware details with the actual
host. `jdk` must be the exact `java` executable used by the workload. Configure
the workload's Java toolchain explicitly; recording `java -version` alone does
not establish that Gradle, Kotlin, Bazel or Xcode used it.

```json
{
  "core": "/tmp/dmbench-cored",
  "cli": "/tmp/dmbench-cli",
  "cwd": "/absolute/path/to/pinned/build-fixture",
  "jdk": "/absolute/path/to/jdk/bin/java",
  "hardware": "Record model, CPU, RAM, power mode, thermal state and background activity",
  "workload": "Record fixture revision, tool versions, cache policy and worker count",
  "evidence_kind": "native-host",
  "command": ["./gradlew", "--offline", "--rerun-tasks", "assemble"],
  "warmups": 2,
  "repetitions": 7,
  "sample_seconds": 1,
  "settle_seconds": 5,
  "timeout_seconds": 1800,
  "core_args": [],
  "desktop": [
    "/usr/bin/env", "JAVA_TOOL_OPTIONS=-Duser.home=/absolute/path/to/private-desktop-home",
    "/absolute/path/to/daemonitor", "--core-socket", "{socket}", "--db", "{db}"
  ]
}
```

```sh
python3 cored/scripts/collector-benchmark.py /tmp/benchmark.json /tmp/results-gradle
```

The output directory must not exist. The harness records its configuration,
OS/architecture, logical CPU count, Java version, source revision/dirty state and
binary SHA-256 hashes. Build binaries from that revision and record Desktop's
revision/package hash separately. Do not call compilation or cross-compilation
a native execution result. Set `evidence_kind` to `container` for container runs
and record host/VM details; those cannot fill native macOS or Windows cells.

Each iteration runs **off** (direct command), **cli** (native `observe`) and, when
configured, **desktop** (the same native observation with Desktop attached).
Order rotates by iteration. Each observed run uses a fresh private DB/socket with
unchanged collector defaults unless `core_args` explicitly records alternatives.
Warm-ups execute every mode and are excluded from statistics. Optional
`warmup_command` uses a shorter equivalent workload before a long soak. State
its limitations when it does not reproduce steady-state workload conditions.

The harness waits for collection and persistence readiness before timing. Desktop
must be a foreground executable that remains running; do not use `open -a`, a
launcher that detaches, or `--jvm-collector`. Use a private Desktop profile (as in the `JAVA_TOOL_OPTIONS` example) or record
matching retention preferences. Otherwise Desktop may restart the core to apply
its retention setting, invalidating the harness-owned process measurement.
The `{db}` placeholder selects the same private database as the core, avoiding
Desktop opening its normal user database. Confirm in Desktop that it uses the
supplied core socket and shows fresh samples. Record this check with the result;
process liveness alone does not prove attachment. Keep the same visible view,
window size and refresh settings across repetitions.

Only harness-owned process groups are stopped. The workload must terminate and
clean up its own persistent build workers before the next pair, or explicitly
document a controlled warm-daemon policy. The harness does not kill shared Gradle
or Bazel daemons. It does not isolate external builds or normalize cache state.

## Workload matrix

Use a separate configuration and output directory per cell. Attach the pinned
fixture, its reproduction commands and complete raw results with each cell.
Replace fixture targets below with real versioned targets; idle Java classes
named after workers are not substitutes for real compilation.

| Workload | Command / required conditions | Current evidence |
|---|---|---|
| Idle | `["python3", "-c", "import time; time.sleep(60)"]`; no builds | Blocked before collector readiness in sandbox |
| Gradle/Kotlin workers | `./gradlew --offline --rerun-tasks assemble`; pinned Kotlin fixture, fixed workers/JDK, actual compilation | Not run |
| Bazel | `bazel build --jobs=8 //:target`; pinned fixture, Bazel version/output base and cache policy | Not run |
| Native macOS Xcode | `xcodebuild -project Fixture.xcodeproj -scheme Fixture -derivedDataPath /tmp/dm-derived build`; record SDK, destination and derived-data policy | Not run |
| High process count | Repeat a real fixture with fixed parallel worker counts; record total and classified process counts, churn and concurrency | Not run |
| Eight-hour soak | One continuous monitored representative build loop, lasting at least 28,800 measured seconds | Not run |

Run the matched off/CLI/Desktop workload matrix separately. For the soak,
select one monitored mode with `"modes": ["desktop"]` (or `["cli"]` for a
CLI-only collector soak), and set `"repetitions": 1`. Omitting `modes` preserves
the full comparison default; empty, duplicate, unknown and unconfigured modes
are rejected. A single-mode soak does not supply the separate paired comparison
matrix and does not create an overhead budget.

Run a versioned workload driver that repeats the same build mix
until eight hours of monotonic time have elapsed, propagates any failed child
exit and records individual build durations. Use its argv as `command`, set
`timeout_seconds` above the expected duration, and use a shorter `warmup_command`
with the same build mix. The harness reports driver wall time; individual build
duration dispersion comes from the driver's log. An eight-hour `sleep` measures
idle stability only. Inspect freshness and DB/WAL growth over the full time
series, and compare beginning/end windows for leaks and deterioration. Never
infer an eight-hour pass from a short smoke run.

| Platform | Native coverage |
|---|---|
| macOS ARM64 | Binaries compile; sandbox prevents collector IPC; no benchmark claim |
| Intel macOS | **Gap: native host required**, including native Xcode |
| Linux | **Gap: native run required**; no container run performed here |
| Windows x64 | **Gap: native run required**; this harness uses Unix sockets/`ps` |
| Windows ARM64 | **Gap: native host and named-pipe/resource sampling harness required**; cross-compilation cannot close this gap |

## Raw data and statistics

Keep `manifest.json`, every `run.json`, `samples.jsonl`, and workload/core/Desktop
logs together. No successful summary is produced when a command fails, the core
or Desktop exits, or the workload times out. Earlier raw results are preserved.
`summary.json` is always marked `measurement_only`; it does not certify release
readiness or that all workloads and platforms have been covered.

| Measurement | Source and interpretation |
|---|---|
| Build duration | Monotonic child wall time; observed modes include native CLI session overhead; excludes core/Desktop startup and teardown |
| Collector CPU / RSS | `ps` cumulative CPU time delta / elapsed time (100% = one core), sampled RSS bytes; not Desktop or JVM probe descendant totals |
| Poll p50/p95 | Existing `/v1/self` last duration, deduplicated by `last_poll_at_ms` |
| Probe failures/timeouts/overruns | Counter differences between first/last sampled values; a counter reset is unknown, not zero |
| Write latency | Existing last storage write duration, deduplicated by `last_write_at_ms` |
| DB growth | End minus start physical DB + WAL + SHM bytes before shutdown; retain component sizes in raw data; not logical row growth |
| Sample freshness | Response observation wall time minus health `process_sampled_at_ms`; not `/v1/self` response time |
| Availability | Missing data stays JSON `null`; measured zero remains zero. IPC/resource/persistence errors are counted explicitly |

P95 uses nearest rank; p50 is reported as `median`. Summaries include
count, min/max and median absolute deviation (MAD). Poll/write distributions
describe **observed distinct last events**, not all collector events: polling
can miss intermediate updates, particularly during stalls. CPU precision is
limited by `ps`; freshness uses wall clocks and requires a stable clock. Future
sample timestamps are counted as clock skew and excluded, rather than clamped to
zero age. Sampling adds IPC and `ps` work to observed modes; report cadence and consider a second
cadence to quantify the observer's measurement cost. Raw samples permit checking
these limits instead of implying exact event histograms.

Duration comparisons match each on run to off in the same repetition. Publish
all pairs, excluded pairs, absolute seconds and paired percentage changes. Small
samples bound only these observations. Re-run unstable cells with more pairs;
do not turn min/max into a population confidence interval.

Derive a proposed regression budget only after the complete matched matrix:
use paired deltas and off/off repeatability runs to quantify noise for each
workload/platform; publish the observed envelope and dispersion, choose a
threshold supported by that noise, then validate it against held-out repetitions
of the same workload. Review CPU, RSS, freshness, errors and growth separately
from build duration. `release_budget` remains null until that evidence and review
exist. There is no fixed overhead promise in this harness.

## Validation and remaining release gates

On 2026-12-04 the issue/PR state and current main were rechecked. This worktree
is based on `2f729636f17b0268c7b70d40bde059cc87f74831`, containing P1 (#751)
and P2 (#752). P3–P6 issues #733–#736 remain open; the final benchmark must be
repeated on a revision containing all six, with source and executable provenance.
Do not treat this preparation as the final run.

Local environment: macOS 27.2.1 (26B131), Darwin ARM64, Go 1.26.2,
Python 3.14.3, Zulu OpenJDK 23.0.2+7 (23.32+11), Xcode 27.2 (27B52).
Hardware model/RAM queries were denied by the sandbox, so hardware is unknown.
This JDK version is environment evidence only; no Java build benchmark ran.

Both `go build ./cmd/daemonitor-cored` and `go build ./cmd/daemonitor-cli`
succeeded using an isolated temporary Go cache and existing modules with network
downloads disabled. Eight focused Python tests passed; the Unix IPC integration
test was skipped because socket binding is denied. No Kotlin production code
changed; the full Gradle suite was left to the host as requested.

A short real-core harness attempt failed before readiness with:

```text
daemonitor-cored: listen unix <temporary socket>: bind: operation not permitted
RuntimeError: collector exited before readiness
```

It produced no comparison summary. The preceding off run was a warm-up and is
not release evidence. No container, Desktop, workload-matrix or eight-hour soak
results were obtained, and no regression budget can be inferred. Run the commands
above on an unrestricted dedicated native host after P1–P6 are integrated, then
attach raw results and fill the matrix before closing #737.
