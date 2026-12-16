"""Compare the running TestFlight helper with an isolated DIRECT collector on macOS."""
import argparse
import json
from pathlib import Path
import subprocess as sp
import tempfile
import time


def read(sock, endpoint):
    return json.loads(sp.check_output([
        "/usr/bin/curl", "--max-time", "3", "-fsS", "--unix-socket", str(sock),
        "http://localhost/v1/" + endpoint]))


def observe(sockets, seconds):
    samples = {}
    last = {}
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        for channel, sock in sockets.items():
            data = read(sock, "processes")
            stamp = data["sampled_at_ms"]
            if stamp == last.get(channel):
                continue
            last[channel] = stamp
            for p in data["processes"] or []:
                key = (channel, p["pid"], p["start_time_ms"], p["type"])
                row = samples.setdefault(key, dict(polls=0, rss=False, cpu_positive=False, cpu_available=False, cwd=False,
                                                   project=False, argv=False))
                row["polls"] += 1
                row["rss"] |= (p["rss_memory_mb"] or 0) > 0
                row["cpu_available"] |= p["cpu_percent"] is not None
                row["cpu_positive"] |= (p["cpu_percent"] or 0) > 0
                row["cwd"] |= bool(p["working_directory"])
                row["project"] |= bool(p["project_path"])
                row["argv"] |= bool(p["command_line"])
                row["last"] = stamp
        time.sleep(1)
    ids = {}
    for (channel, pid, start, role), row in sorted(samples.items()):
        label = ids.setdefault((pid, start), len(ids) + 1)
        print(channel, label, role, "present" if row.pop("last") == last[channel] else "gone", row)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("store_socket")
    parser.add_argument("direct_binary")
    parser.add_argument("--seconds", type=int, default=45)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(dir="/tmp") as folder:
        sock = Path(folder) / "direct.sock"
        proc = sp.Popen([args.direct_binary, "--socket", str(sock), "--db", folder + "/direct.db"],
                        stderr=sp.DEVNULL)
        try:
            for _ in range(100):
                if sock.exists() or proc.poll() is not None:
                    break
                time.sleep(.1)
            sockets = {"APP_STORE": args.store_socket, "DIRECT": sock}
            for channel, path in sockets.items():
                health = read(path, "health")
                if channel == "DIRECT" and health["pid"] != proc.pid:
                    raise RuntimeError("Unexpected DIRECT process")
                if health["distribution"] != channel or health["status"] != "ok":
                    raise RuntimeError("Unexpected collector channel or health")
                print(channel, health["version"], health["pid"], flush=True)
            observe(sockets, args.seconds)
        finally:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(timeout=10)


if __name__ == "__main__":
    main()
