# Disposable G1 counter proof for #902

This directory is research only. Nothing imports it, packages it, or changes the
collector. `HeapProbe.java` uses the JDK's internal jvmstat **file protocol** as a
reference reader. It is not a proposed Store dependency or a production parser.

The Python tests compile into a temporary directory and launch only their own
G1 JVM. At retained allocations of 8, 24 and 48 MiB they compare the sum of three
numeric space-used counters against in-process `MemoryMXBean` used heap, in bytes.
They require the counter file and all three readings and independently check each accuracy
error against max(2 MiB, 5%). They also test absent files and `-XX:-UsePerfData`.
Missing counters produce `missing`, never zero, RSS, or `-Xmx`.

From the repository root on macOS, with an explicit JDK 17, 21 or 25 home:

```sh
SPIKE_JAVA_HOME=/path/to/jdk python3 -B scripts/spikes/store-heap/test_heap_probe.py
```

The default includes a separate `jcmd GC.heap_info` control with enabled and
disabled perfdata. Use a short writable `TMPDIR` for its Unix socket. To keep all
temporary writes in this worktree, including a long worktree where attach cannot
create its socket:

```sh
mkdir -p .spike-902/tmp
TMPDIR="$PWD/.spike-902/tmp" SPIKE_DIRECT_CONTROL=0 \
  SPIKE_JAVA_HOME=/path/to/jdk \
  python3 -B scripts/spikes/store-heap/test_heap_probe.py
```

That explicit opt-out reports one skipped test and establishes **no Direct
parity**. Remove the empty scratch directory after the run. Do not run this proof
against user processes or retain raw perfdata. The proof prints only allocation
size and numeric heap measurements. It reads no SSH profiles or credentials.

This small steady-state fixture does not establish busy-build accuracy, atomic
multi-counter acquisition, arbitrary GC layouts, native parser safety, process
identity, bookmark grants or installed sandbox access. The JVM's periodic sampler
may lag allocations. Missing/disabled perfdata invalidates availability even if
all available pairs are accurate. The reader's three counters must not be
generalized to other collectors without a layout-specific validation.

See [current results and outstanding checks](../../../docs/verification/902-consolidation-evidence.md).
