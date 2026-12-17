"""Synthetic G1 counters for the zero versus missing case. Run with Python 3."""
from pathlib import Path
import os
import struct
import subprocess
import tempfile


def entry(key, kind, units, value):
    key = key.encode() + b"\0"
    vector = len(value) if kind == b"B" else 0
    offset = 20 + len(key)
    return struct.pack("<IIIcBBBI", offset + len(value), 20, vector, kind, 1, units, 2, offset) + key + value


def fixture(path, count):
    records = [entry("sun.gc.collector.0.name", b"B", 5, b"G1 Young\0")]
    def scalar(name, units, number):
        records.append(entry("sun.gc." + name, b"J", units, struct.pack("<Q", number)))

    for generation, spaces in [(0, 3), (1, 1)]:
        for space in range(spaces):
            scalar(f"generation.{generation}.space.{space}.used", 2, 1)
    if count is not None:
        scalar("collector.0.invocations", 4, count)
    payload = b"".join(records)
    path.write_bytes(bytes.fromhex("cafec0c001020001") +
                     struct.pack("<IIQII", len(payload) + 32, 0, 0, 32, len(records)) + payload)


with tempfile.TemporaryDirectory() as tmp:
    binary, target = Path(tmp) / "reader", Path(tmp) / "data"
    subprocess.run(["clang", Path(__file__).with_name("read.c"), "-o", binary], check=True)
    for value in [None, 0, 42]:
        fixture(target, value)
        output = subprocess.check_output([binary, target], env=dict(os.environ, PROBE_METRICS="1"))
        heap, mask, meta, young, *_ = map(int, output.split())
        assert heap == 4 and mask == (0 if value is None else 2) and young == (value or 0)
