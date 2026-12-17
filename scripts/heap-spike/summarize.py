"""Summarize gradle.py JSON lines, including missing and disabled samples."""
import json
import sys
from collections import defaultdict

runs = defaultdict(list)
for line in sys.stdin:
    row = json.loads(line)
    runs[row["jdk"], row["disabled"]].append(row)

if not runs:
    sys.exit("No samples")
print("JDK disabled ticks files paired accurate slow rapid max_error_MiB denied/probes")
for (jdk, disabled), rows in runs.items():
    if [r["tick"] for r in rows] != list(range(40)):
        sys.exit(f"Incomplete or duplicate run for {jdk}")
    pairs = [r for r in rows if r["used"] is not None]
    errors = [abs(r["ref"] - r["used"]) / (1 << 20) for r in pairs]
    probes = [r["denied"] for r in rows if r["denied"] is not None]

    def accuracy(samples):
        return f'{sum(r["accurate"] for r in samples)}/{len(samples)}'

    print(jdk, disabled, len(rows), sum(r["exists"] for r in rows), len(pairs),
          accuracy(pairs), accuracy([r for r in pairs if r["tick"] < 20]),
          accuracy([r for r in pairs if r["tick"] >= 20]),
          round(max(errors), 2) if errors else "-", f"{sum(probes)}/{len(probes)}")
    metrics = [r for r in rows if r.get("native")]
    if not metrics:
        continue
    meta_errors, pause_errors, total_errors = [], [], []
    pauses_exact = totals_exact = 0
    for r in metrics:
        meta, count, ms, pause_count, pause_ms = r["mx"]
        used, pauses, elapsed, *concurrent = r["native"]
        other, other_ms = concurrent or (0, 0)
        meta_errors.append(abs(meta - used))
        pause_errors.append(abs(elapsed - pause_ms))
        total_errors.append(abs(elapsed + other_ms - ms))
        pauses_exact += pauses == pause_count
        totals_exact += pauses + other == count
    print("  paired", len(metrics), "with collector 2", sum(len(r["native"]) == 5 for r in metrics),
          "max metaspace error (bytes)", max(meta_errors),
          "exact pause/total counts", pauses_exact, totals_exact,
          "max pause/total error (ms)", round(max(pause_errors), 3), round(max(total_errors), 3))
