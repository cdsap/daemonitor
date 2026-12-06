# 1.4.1 benchmark data and reproduction

Product source: `bbb4d1dd4ab4ca135df8d07f58ad371e7c1435e2`.
Gradle workload source: `2292e269ed3db42b39f3e55163db0ff9e05bad27`.
Synthetic native fixture archive: local source commit
`fa1dbe6ff3c22f2d2960b53a8336b1b7e8b24144` (the complete source is included here).

`summary.json` contains the reviewed, scoped elapsed-time regression envelopes,
every training and held-out pair, and resource/availability limitations.
`measurements.tar.gz` contains all 205 measured and 43 warm-up run records,
one-second collector samples, five-second aggregate process/host counts,
per-build timings, configuration and manifests. `DATASET.json` indexes each
member with its byte count and SHA-256 hash. Empty off-mode sample streams mean
that no collector was running; they are not zero-valued collector measurements.

Only aggregate telemetry and synthetic workload timing events are included.
Personal checkout/JDK paths are replaced with explicit `<...>` aliases in
metadata. Full stdout/stderr, process snapshots, PIDs, command lines, host/session
identifiers and databases are excluded. Normalization changes metadata paths,
not numeric measurements. The preserved original harness hash identifies the
local diagnostic copy, which only retained a private DB after failures; successful
timing and telemetry logic matches the committed harness.
`failure-retention.patch` records that exact diagnostic-only change. It is
optional for a reproduction: copy the committed harness outside the checkout,
apply the patch to that copy and keep running it with the product checkout as
the working directory. Retained databases remain private and are not included
in this published bundle.

## Prepare a native macOS ARM64 reproduction

The recorded host was Mac16,11, 48 GiB RAM, 14 logical CPUs, macOS 27.2.1,
Xcode 27.2 (27B52), Bazel 9.3.3, Python 3.14.3 and Zulu JDK 21.0.12+8.
The Desktop runtime also used JDK 21.0.12. Reproductions on different hardware,
SDKs, JDKs, power modes or background load are separate observations.

From a clone containing these commits:

```sh
git worktree add --detach /tmp/dm141-product bbb4d1dd4ab4ca135df8d07f58ad371e7c1435e2
git worktree add --detach /tmp/dm141-workload 2292e269ed3db42b39f3e55163db0ff9e05bad27
export JAVA_HOME=/absolute/path/to/jdk-21
export PATH="$JAVA_HOME/bin:$PATH"
cd /tmp/dm141-product
./gradlew createDistributable stageNativeDaemonitorCli --no-daemon
cd /tmp/dm141-workload
./gradlew :core:test :core-ipc:compileKotlin --no-daemon
```

Use an absolute path to this evidence directory as `EVIDENCE_DIR`. Bazel 9.3.3
and native Xcode must already be installed. Prepare dependencies outside timed
runs; the recorded Gradle workload runs offline.

```sh
export EVIDENCE_DIR=/absolute/path/to/docs/verification/1.4.1
mkdir /tmp/dm141-fixture
tar -xzf "$EVIDENCE_DIR/workload-fixture.tar.gz" -C /tmp/dm141-fixture
python3 "$EVIDENCE_DIR/prepare-configs.py" /tmp/dm141-product /tmp/dm141-workload /tmp/dm141-fixture "$JAVA_HOME" /tmp/dm141-results
```

The generator checks pinned checkouts, the JDK environment, Bazel version and
packaged binaries. It writes portable local configurations without starting
workloads. Use a new results root on each reproduction; never overwrite a run.

## Run the selected measurements sequentially

The soak is one monitored run with a short equivalent build-cycle warm-up.
It repeats real Gradle/Kotlin, Bazel, Xcode and sixteen-job native builds for
at least 28,800 monotonic seconds. A final complete cycle can extend that time.

```sh
cd /tmp/dm141-product
TMPDIR=/private/tmp python3 cored/scripts/collector-benchmark.py /tmp/dm141-results/configs/soak.json /tmp/dm141-results/soak
```

For each of `idle`, `gradle`, `bazel`, `xcode`, `high-process` and
`sustained-workers`, run its `matrix-`, `noise-` and `heldout-` configurations
in that order. For example:

```sh
TMPDIR=/private/tmp python3 cored/scripts/collector-benchmark.py /tmp/dm141-results/configs/matrix-gradle.json /tmp/dm141-results/matrix-gradle
TMPDIR=/private/tmp python3 cored/scripts/collector-benchmark.py /tmp/dm141-results/configs/noise-gradle.json /tmp/dm141-results/noise-gradle
TMPDIR=/private/tmp python3 cored/scripts/collector-benchmark.py /tmp/dm141-results/configs/heldout-gradle.json /tmp/dm141-results/heldout-gradle
```

Each matrix uses one warm-up and seven measured repetitions per mode. Off-only
repeatability uses four measurements; held-out validation uses three per mode.
Order rotates between modes. Do not overlap measurements. The original run
prevented idle sleep and used an interactive host with uncontrolled background
activity. Retain equivalent power/view settings and record any differences.

The fixture README records cache policy: actual Kotlin compilation with a warm
compiler daemon; Bazel batch builds with a changed action environment to force
real compilation; Xcode clean/build with private derived data. The sixteen-job
native cell was too brief for strong process-count evidence. The separate real
JUnit cell uses sixteen requested forks, one class per fork and 256 MiB heaps;
the measured final run observed thirteen test workers concurrently. Native
compiler fixture sources are synthetic; the Gradle workload is real repository
code. No unrelated build daemons are killed.

Review raw data before sharing new runs: the committed harness's full logs can
include process/project details. The data bundle here deliberately excludes them.
See [the reviewed performance receipt](../1.4.1-performance.md) for conclusions,
limitations and platform gaps. No release is published by these commands.
