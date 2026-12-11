# 1.5.0 workload and SSH measurements

Measured against `81bb0ac663184a1430f86bcd17c3ba26331bcd64`.
The local collector comparison used the 1.4.1 evidence revision
`bbb4d1dd4ab4ca135df8d07f58ad371e7c1435e2`. Both binaries were built with Go
1.27.5. The candidate's unstamped development version string was `1.4.1`.
The runs used a MacBookPro18,2 (arm64, 10 logical CPUs, 64 GiB, macOS 26.2) and
a Lima VZ Ubuntu 26.10 aarch64 guest (2 vCPUs, about 1.9 GiB, Linux 7.3.0).
The Mac used OpenSSH 10.0p2. Host background activity, network conditions
outside the VZ guest, and thermal or power state were uncontrolled.

## Review of diagnostic false positives

On macOS, run the collector with a fresh database and its default 2-second
cadence. Use JDK 21.0.13.1 and Gradle 9.6.1 at the candidate revision. Repeat
the following command nine times and record the start and successful finish
of each invocation. Continue sampling for at least 125 seconds after the last
build.

```sh
./gradlew --offline --rerun-tasks --max-workers=2 :core:test :core-ipc:compileKotlin
```

The nine invocations completed in a 165-second build window. The recovery
window began at the last successful finish and lasted 125 seconds. The review
covered 25 observable Gradle and Kotlin daemon and worker incarnations in
the build window and five persistent daemons in recovery. The collector
also saw other resident daemons on the host. This was a shared development
host.

The Linux guest ran 18 successful recompilations of the pinned Commons
Codec main Java sources, with a five-second pause between compilations. Its
review used the persistent Gradle daemon's 138 seconds of recorded samples.
The workload and command are described below.

For each recorded incarnation, send a GET to `/v1/diagnostics` with
`schema_version=1`, the core's `host_id`, the recorded `pid` and OS
`create_time_ms`, both window endpoints in the core's clock, and `limit=5000`.
The build and recovery windows come from the workload log. Compare the rule
assessments with the successful builds, the known recovery period and the
process creation and observation times. The review records all eight rule
results for every included incarnation. It omits raw paths, arguments and
identities.

| Observation | Review |
| --- | --- |
| macOS build window | 25 informational churn results. The persistent daemons were already present at first collection. Short worker lifetimes often left too few samples for memory rules. No warning or high result. |
| macOS recovery | No detections. The compiling Gradle daemon was sampled 62 times in recovery and its RSS stayed within 614–616 MiB. |
| Linux compilation window | One informational churn result for a warm, already-running daemon first seen in the window. RSS rose 49 MiB over 138 seconds. No warning or high result. |
| Unavailable evidence | Idle retention had no explicit idle input, including in the logged recovery period. The reviewed JVMs lacked stored total GC count evidence. |

One macOS Gradle daemon grew 26 MiB in RSS and 58 MiB in used heap.
The combined rule returned the expected `NO_DIAGNOSTIC` assessment, but its
explanation described flat RSS and a stable heap. The informational churn
messages also described arrivals for processes already running at first sighting.
The measurement records include three exploratory replays with revised wording.
Those replays preserved the assessments. The revised wording was tested locally
and is separate from the results collected at the pinned candidate revision.

These checks cover ordinary compilation, tests and recovery on the measured
hosts. They do not estimate a false-positive rate for other projects,
demonstrate detection of a known leak, or establish the cause of a resource
change. CPU contention reflects aligned samples. GC and idle retention require
their own evidence.

## Query latency and transfer receipts

The three modes queried a single candidate core and database in the guest.
The Unix HTTP client and the stdio bridge client ran in the guest. The SSH
client ran on macOS with strict host key verification, batch authentication,
multiplexing disabled and an existing pinned guest host key. Use one persistent
connection per endpoint and mode. The stdin and stdout bridge uses newline
delimited JSON. For each request, send an ID, version 1, method GET and the
path. Require the corresponding ID, HTTP status 200 and a complete body.

For each endpoint, run six batches per mode with 51 serial reads in each
batch. Rotate the order of the three modes between batches. Use a monotonic
clock around each write through full response read. The first sample includes
connection establishment and, for SSH, authentication and bridge startup.
Treat the following 50 reads as warm. Use a fixed query window for diagnostics.
The health and process batches ran while the guest build loop was active.
The diagnostics batches queried the recorded Gradle window at the end of
that loop. Guest loop milestones can fall between batches.

| Endpoint | Unix warm p50 / p95 (ms) | Guest bridge warm p50 / p95 (ms) | SSH warm p50 / p95 (ms) | SSH first response p50 (ms) |
| --- | ---: | ---: | ---: | ---: |
| Health | 0.325 / 1.433 | 0.666 / 3.896 | 1.238 / 5.517 | 181.708 |
| Processes | 0.420 / 0.767 | 0.959 / 2.039 | 1.231 / 2.521 | 114.748 |
| Diagnostics | 0.576 / 0.925 | 1.136 / 2.688 | 1.335 / 2.072 | 123.163 |

Warm percentiles pool 300 observations per mode and endpoint. The p95 uses
the nearest rank. The warm SSH median exceeded the Unix median by 0.76–0.91
ms on this VM route. This includes bridge framing and client processing.
The process snapshot was live and its body varied from 35,777 to 48,194 bytes
across the three modes, with SSH responses clustered at the smaller end.

Take the sent and received counts from OpenSSH's verbose `Transferred` line
after the session closes. Each count includes the 51 reads, framing and
connection overhead measured by OpenSSH. It omits lower-layer headers.

| Endpoint | Sent bytes per session | Received bytes per session |
| --- | ---: | ---: |
| Health | 7,976 | 41,080 |
| Processes | 9,132 | 2,058,436–2,060,884 |
| Diagnostics | 17,968 | 1,017,832 |

## Paired collector workload

The guest used Commons Codec main Java sources at
`351cb22e1e1948aaabb39a463dce631bea156125`. Copy `src/main/java` to a
private Gradle project with `plugins { id "java" }` and
`rootProject.name = "codec-measure"`. The source checkout does not need its
original Maven build. Use Gradle 8.10.2 and Linux OpenJDK 21.0.13.1. Prewarm
the shared Gradle daemon once with this command and preserve it across modes.

```sh
gradle --offline --max-workers=2 --rerun-tasks compileJava
```

Keep four modes on the same guest: collector off, the 1.4.1 baseline core, the
candidate core, and the candidate with a macOS SSH reader. Use default
collector cadences and a fresh database and socket in each collector run.
Allow five seconds of settling after core health becomes available, or a
five-second wait in off mode. In SSH mode start the read-only bridge against
that run's socket and database, wait for a successful `/v1/processes` read,
and continue at 0.5-second intervals through all timed builds. In each mode,
time three consecutive successful recompilations individually with a monotonic
clock. Capture local `/v1/self` immediately before and after the timed group
in the three collector modes. Vary the starting mode round-robin. Compare
the sum of the three build durations within each round.

The first complete round was a warm-up. Seven measured rounds followed,
with 21 timed compilations per mode. The first attempted round ended early
when the reader outlived its collector and was excluded. The completed
rounds kept the collector alive until the reader disconnected.

| Mode | Median time for three compiles (s) | Observed range (s) |
| --- | ---: | ---: |
| Off | 2.281 | 2.079–2.647 |
| 1.4.1 baseline | 2.372 | 1.754–3.361 |
| Candidate | 2.292 | 2.017–2.631 |
| Candidate with SSH reader | 2.953 | 2.267–3.231 |

The within-round median difference for candidate SSH minus candidate
without a reader was +0.373 seconds per three compilations, with individual
differences from +0.021 to +1.173 seconds. Candidate minus 1.4.1 had a
within-round median difference of +0.213 seconds, with individual
differences from −1.303 to +0.689 seconds. The final poll-duration readings
spanned 19–70 ms across the measured collector runs, and the overrun counter
increased by zero in each run. These short runs did not collect collector CPU
or RSS time series.

The [measurement records](measurements.jsonl) include the warm-up and every
completed query batch and build round. Each query sample stores elapsed
milliseconds and response body bytes, in that order. OpenSSH counts and
the reviewed diagnostic assessments are included. Each measurement uses its
local monotonic clock because the guest and Mac wall clocks differed.

The guest preparation used warm JVM and file caches. These observations
apply to one short Gradle/Java compilation workload in a guest. They provide
no paired Kotlin-worker, Bazel, native Xcode, high-process-count, Desktop, or
eight-hour soak result. The native Xcode SDK was unavailable on the macOS
client. The earlier 1.4.1 macOS data remains a separate local-only baseline.

## Native macOS Bazel collector comparison

The same Mac ran Bazel 9.3.3 and Apple clang 21.0.0 (`clang-2100.1.1.101`), with
native Go 1.27.5 binaries from `bbb4d1dd4ab4ca135df8d07f58ad371e7c1435e2`
(1.4.1 evidence baseline) and `f13d4aa58c9c778eb71c83e5c5880656684c8524`
(candidate). The machine had other background activity.

In an isolated workspace with an empty `MODULE.bazel`, create a Starlark rule
with 16 C file inputs and one `ctx.actions.run_shell` action per file. Declare
each `<source basename>.o` as an output and return the objects in `DefaultInfo`.
The action runs `/usr/bin/clang -O2 -c "$1" -o "$2"`, with the source and object
paths as its arguments. Generate one `unsigned unitN(unsigned v)` function per
source. Its body applies `v = (v ^ (v >> shift)) * multiplier + constant` for
64 steps (`shift = j % 7 + 1`, `multiplier = 2*j + 1`, and
`constant = build_stamp + N + j`, for `j` from 0 to 63), then returns `v`.
Use unsigned integer constants and change `build_stamp` for every invocation
to invalidate all 16 compile actions. Generate the sources before timing.

Prewarm one server and run `bazel --ignore_all_rc_files --output_user_root=ROOT
build --jobs=4 //:fixture` for each build, using the same private output user
root. Compare off, baseline core, and candidate core. For core modes, use a fresh
socket and database, confirm the ground-truth Bazel server PID appears in
`/v1/processes`, then settle for two seconds. Use the same two-second wait in
off mode. Keep default collector cadences. Time each command with a monotonic
clock and capture `/v1/self` before and after each timed pair for core modes.
Rotate mode order each round. Exclude the first full round as warm-up. Verify
the server PID again after the timed runs and shut down the isolated server.

Five measured rounds completed with ten builds per mode. Each build executed
all 16 compile actions. The [raw measurements](bazel-measurements.jsonl)
include the warm-up and the before and after collector snapshots.

| Mode | Median time for two builds (s) | Observed range (s) |
| --- | ---: | ---: |
| Off | 0.593 | 0.572–0.610 |
| 1.4.1 baseline | 0.586 | 0.575–0.650 |
| Candidate | 0.609 | 0.590–0.635 |

The median within-round difference for candidate minus baseline was +0.025
seconds per two builds, with an observed range of −0.015 to +0.030 seconds.
Across the measured before and after reads, the last poll duration ranged
from 146 to 182 ms, and the overrun counter stayed at zero. The fixture
measures short local C builds and leaves SSH, Desktop, and sustained load as
separate benchmark cells.
