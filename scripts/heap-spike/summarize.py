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
