# Bazel native action rows (#874)

## Change and contract

Previously, unclassified descendants with validated Bazel ancestry were sampled
only into hidden server rollups. Native compilers/linkers could therefore
contribute to action counts and subtree RSS without appearing in CLI snapshots.
The compiler executable list also omitted GCC, cc1/cc1plus and collect2.

Such tools now produce `BAZEL_ACTION` rows. Other native executables require a
sandbox ancestor. Shell/sandbox wrappers remain hidden rollup samples; standalone
unowned compilers are not promoted. Existing worker/test classification takes
precedence. Persistent-worker counts do not include action rows.

Rows use the existing platform metrics and snapshot JSON contract:

- `pid`, `parent_pid`, `start_time_ms` identify the sampled process.
- `owner_pid`, `owner_start_time_ms` identify the owning server incarnation,
  including through intermediate wrappers. Existing ancestry validation rejects
  missing identities, reused PIDs, cycles and excessive depth.
- `resident_bytes` is nullable; `rss_memory_mb` retains its compatibility integer
  representation (zero if RSS is unavailable). Consumers must use
  `resident_bytes: null` to distinguish unavailable RSS from measured zero.
- Sampling remains periodic. A process that starts and exits between polls can
  be absent. No retroactive process rows or action peaks are invented.

Kotlin snapshot consumers recognize the additive row type rather than discarding
it. Native rows do not trigger JVM probes. Server rollups still count each sampled
process once, and sandbox counts remain per invocation rather than per tool.

## Local verification (2026-12-12, macOS)

The real-OS process fixture retained two independent trees across three snapshots
separated by one-second waits. The executable images were copies of the Go test
binary, not actual Bazel, Linux sandbox or compiler executables. Actual spawned
PIDs and validated snapshot ownership from the final run were:

| Server PID | Wrapper PID (`linux-sandbox`) | Shell PID (`sh`) | Tool PID (`g++`) | Owner start (Unix ms) |
| --- | --- | --- | --- | --- |
| 95139 | 95140 | 95141 | 95142 | 1797091488281 |
| 95143 | 95144 | 95145 | 95146 | 1797091488501 |

Both servers had distinct output-base arguments. Each tool row retained its own
server PID/start throughout. RSS was checked against the nullable byte metric;
an injected unavailable platform measurement remained null with compatibility
RSS zero. Stopping one tree removed its rows while retaining the other tree.
The new process-row regression failed before the fix because the tool row was
missing. Existing rollup-only tests did not cover that omission.

Passed:

- `cd cored && go test ./internal/poll ./internal/classification ./internal/model ./internal/render ./internal/command -count=1`
- `./gradlew :core-ipc:test --tests '*GoCoreSnapshotParserClassificationTest' :core:test --tests '*GradleProcessClassifierTest' --tests '*ProcessFormattersTest' --tests '*LiveMetricLabelsTest' --no-daemon`
- `./gradlew compileKotlin --no-daemon`
- Linux amd64 cross-compilation of the poll test binary.

The checks used isolated local caches. The full repository suite was not run.

## Outstanding Linux acceptance run

Actual Ubuntu/Bazel reproduction remains unverified: the implementation host was
macOS and its sandbox denied access to the Docker socket. The fixture above does
not establish behavior of Bazel 9.3.3 or Linux process namespaces.

On a Linux host with Bazel 9.3.3, g++, and permission to create Linux sandboxes:

```sh
cd cored
DAEMONITOR_BAZEL_INTEGRATION=1 go test ./internal/poll \
  -run '^TestBazelLinuxNativeActions$' -count=1 -v -timeout=5m
```

The opt-in test compiles a C++ executable through Bazel, warms two servers using
different output bases, and runs a native action allocating 32 MiB for 15 seconds
under each server with `--spawn_strategy=linux-sandbox`. It requires both action
rows over three consecutive one-second polls, independently walks OS parents and
start times, requires a real `linux-sandbox` ancestor, and logs ground truth beside
snapshot JSON. It then completes a short native action entirely between polls and
checks that finished action rows are absent. Bazel configuration files are ignored;
servers are shut down and temporary workspaces removed during cleanup. Bazel may
need network access to obtain its own dependencies. Preserve the verbose output
as Linux acceptance evidence; cross-compilation alone does not satisfy this gate.
