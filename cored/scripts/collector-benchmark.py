#!/usr/bin/env python3
"""Matched native collector runs. Uses existing /v1/self; no collector changes."""
import argparse
import hashlib
import http.client
import json
import math
import os
from pathlib import Path
import platform
import signal
import socket
import statistics
import subprocess
import tempfile
import threading
import time


def stats(values):
    values = sorted(v for v in values if v is not None)
    if not values:
        return None
    median = statistics.median(values)
    return dict(n=len(values), min=values[0], max=values[-1], median=median,
                p95=values[math.ceil(.95 * len(values)) - 1],
                mad=statistics.median(abs(v - median) for v in values))


def cpu_seconds(value):
    days, _, clock = value.rpartition("-")
    total = 0.0
    for part in clock.split(":"):
        total = total * 60 + float(part)
    return total + (int(days) * 86400 if days else 0)


def get(endpoint, path):
    connection = http.client.HTTPConnection("localhost", timeout=2)
    connection.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    connection.sock.settimeout(2)
    try:
        connection.sock.connect(endpoint)
        connection.request("GET", path)
        response = connection.getresponse()
        if response.status != 200:
            raise RuntimeError(f"{path}: HTTP {response.status}")
        return json.load(response)
    finally:
        connection.close()


def sample(endpoint, pid, db):
    row = {"wall_ms": time.time_ns() // 1_000_000,
           "monotonic_s": time.monotonic()}
    try:
        row["self"] = get(endpoint, "/v1/self")
        health = get(endpoint, "/v1/health")
        # Do not persist paths, process argv, environment or host identifiers.
        row["health"] = {k: health.get(k) for k in (
            "process_sample_ready", "process_sampled_at_ms",
            "persistence_ready", "last_persisted_at_ms", "sample_count")}
        row["wall_ms"] = time.time_ns() // 1_000_000
        if health.get("persistence_error"):
            row["persistence_error"] = True
    except (OSError, ValueError, http.client.HTTPException, RuntimeError) as error:
        row["ipc_error"] = type(error).__name__
    try:
        result = subprocess.run(["ps", "-p", str(pid), "-o", "time=", "-o", "rss="],
                                capture_output=True, text=True, check=True)
        cpu, rss = result.stdout.split()
        row.update(cpu_seconds=cpu_seconds(cpu), rss_bytes=int(rss) * 1024)
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        row["resource_error"] = type(error).__name__
    row["db_bytes"] = {}
    for suffix in ("", "-wal", "-shm"):
        try:
            size = Path(str(db) + suffix).stat().st_size
        except FileNotFoundError:
            # SQLite can remove sidecars while checkpointing.
            size = 0
        row["db_bytes"][suffix or "main"] = size
    return row


def summarize(rows):
    result = {}
    for label, stamp, value in (("poll_ms", "last_poll_at_ms", "poll_duration_ms"),
                                ("write_ms", "last_write_at_ms", "storage_write_duration_ms")):
        events = {}
        for row in rows:
            metrics = row.get("self", {}).get("metrics", {})
            if metrics.get(stamp, 0) > 0:
                events[metrics[stamp]] = metrics.get(value)
        result[label] = stats(events.values())
    metrics = [r["self"]["metrics"] for r in rows if "self" in r]
    for counter in ("probe_success_total", "probe_failure_total", "probe_timeout_total",
                    "poll_overrun_total"):
        values = [m[counter] for m in metrics if counter in m]
        result[counter + "_delta"] = (
            values[-1] - values[0] if len(values) >= 2
            and all(b >= a for a, b in zip(values, values[1:])) else None)
    result["rss_bytes"] = stats(r.get("rss_bytes") for r in rows)
    resources = [r for r in rows if "cpu_seconds" in r]
    result["collector_cpu_seconds"] = None
    result["collector_cpu_pct_one_core"] = None
    if len(resources) >= 2:
        first, last = resources[0], resources[-1]
        delta = last["cpu_seconds"] - first["cpu_seconds"]
        elapsed = last["monotonic_s"] - first["monotonic_s"]
        if delta >= 0 and elapsed > 0:
            result["collector_cpu_seconds"] = delta
            result["collector_cpu_pct_one_core"] = 100 * delta / elapsed
    ages = [r["wall_ms"] - r["health"]["process_sampled_at_ms"]
            for r in rows if r.get("health", {}).get("process_sampled_at_ms", 0) > 0]
    result["freshness_ms"] = stats(age for age in ages if age >= 0)
    result["clock_skew_samples"] = sum(age < 0 for age in ages)
    result["ipc_errors"] = sum("ipc_error" in r for r in rows)
    result["resource_errors"] = sum("resource_error" in r for r in rows)
    result["persistence_errors"] = sum(r.get("persistence_error", False) for r in rows)
    result["db_growth_bytes"] = (sum(rows[-1]["db_bytes"].values()) -
                                  sum(rows[0]["db_bytes"].values())
                                  if rows and "db_bytes" in rows[0] else None)
    return result


def comparisons(runs):
    result = {}
    for mode in ("cli", "desktop"):
        changes, excluded = [], 0
        for run in runs:
            if run["mode"] != mode:
                continue
            off = next((r for r in runs if r["mode"] == "off"
                        and r["repetition"] == run["repetition"]), None)
            if off is None:
                continue
            if run["exit_code"] == off["exit_code"] == 0 and off["seconds"] > 0:
                changes.append(100 * (run["seconds"] / off["seconds"] - 1))
            else:
                excluded += 1
        if changes or excluded:
            result[mode] = {"paired_duration_delta_pct": stats(changes),
                            "excluded_pairs": excluded}
    return result


def stop(process):
    if process is None:
        return
    # Only signal the session created for this harness child, never a discovered PID.
    try:
        os.killpg(process.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
        process.wait()


def run_once(config, mode, directory, command):
    core = desktop = workload = None
    rows = []
    with tempfile.TemporaryDirectory(prefix="dmbench-") as temporary:
        endpoint, db = str(Path(temporary) / "core.sock"), Path(temporary) / "watcher.db"
        with (directory / "core.log").open("w") as core_log, \
                (directory / "desktop.log").open("w") as desktop_log, \
                (directory / "workload.log").open("w") as workload_log, \
                (directory / "samples.jsonl").open("w") as raw:
            try:
                if mode != "off":
                    core = subprocess.Popen([config["core"], "-socket", endpoint,
                                             "-db", str(db), *config.get("core_args", [])],
                                            stdout=core_log, stderr=core_log,
                                            start_new_session=True)
                    deadline = time.monotonic() + 30
                    while True:
                        if core.poll() is not None:
                            raise RuntimeError("collector exited before readiness")
                        try:
                            health = get(endpoint, "/v1/health")
                            if health.get("process_sample_ready") and health.get("persistence_ready"):
                                break
                        except (OSError, http.client.HTTPException):
                            pass
                        if time.monotonic() >= deadline:
                            raise RuntimeError("collector readiness timed out")
                        time.sleep(.1)
                    if mode == "desktop":
                        desktop = subprocess.Popen(
                            [arg.replace("{socket}", endpoint).replace("{db}", str(db))
                             for arg in config["desktop"]],
                            stdout=desktop_log, stderr=desktop_log, start_new_session=True)
                    time.sleep(config["settle_seconds"])
                observed = command
                if mode != "off":
                    observed = [config["cli"], "--socket", endpoint, "--no-autostart",
                                "observe", "--", *command]

                def record():
                    row = sample(endpoint, core.pid, db)
                    rows.append(row)
                    raw.write(json.dumps(row) + "\n")
                    raw.flush()

                if core:
                    record()
                started = time.monotonic()
                workload = subprocess.Popen(observed, cwd=config["cwd"],
                                            stdout=workload_log, stderr=workload_log,
                                            start_new_session=True)
                finished = threading.Event()
                completion = []

                def wait_for_workload():
                    workload.wait()
                    completion.append(time.monotonic())
                    finished.set()

                threading.Thread(target=wait_for_workload, daemon=True).start()
                while not finished.is_set():
                    remaining = config["timeout_seconds"] - (time.monotonic() - started)
                    if remaining <= 0:
                        raise RuntimeError("workload exceeded timeout_seconds")
                    if finished.wait(min(config["sample_seconds"], remaining)):
                        break
                    if core:
                        if core.poll() is not None or (desktop and desktop.poll() is not None):
                            raise RuntimeError("observer exited during workload")
                        record()
                elapsed = completion[0] - started
                if core:
                    if core.poll() is not None or (desktop and desktop.poll() is not None):
                        raise RuntimeError("observer exited during workload")
                    record()
                return dict(mode=mode, seconds=elapsed, exit_code=workload.returncode,
                            telemetry=summarize(rows))
            finally:
                stop(workload)
                stop(desktop)
                stop(core)


def capture(command):
    return subprocess.run(command, capture_output=True, text=True, check=True).stdout.strip()


def selected_modes(config):
    available = ["off", "cli"] + (["desktop"] if config.get("desktop") else [])
    modes = config.get("modes", available)
    if (not isinstance(modes, list) or not modes
            or any(mode not in available for mode in modes)
            or len(set(modes)) != len(modes)):
        raise ValueError("modes must be a non-empty unique subset of available off/cli/desktop modes")
    return modes


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("config", type=Path)
    parser.add_argument("output", type=Path, help="new private results directory")
    args = parser.parse_args()
    if platform.system() not in ("Darwin", "Linux"):
        parser.error("native Windows named-pipe/resource sampling is not implemented")
    config = json.loads(args.config.read_text())
    for key in ("core", "cli", "cwd", "command", "hardware", "jdk", "workload",
                "evidence_kind", "warmups", "repetitions", "sample_seconds",
                "settle_seconds", "timeout_seconds"):
        if key not in config:
            parser.error(f"missing config key: {key}")
    if config["warmups"] < 1 or config["repetitions"] < 1:
        parser.error("at least one warm-up and repetition required")
    if not all(isinstance(config[k], int) for k in ("warmups", "repetitions")):
        parser.error("warmups and repetitions must be integers")
    for key in ("command", "warmup_command", "desktop", "core_args"):
        if key in config and (not isinstance(config[key], list)
                              or not all(isinstance(arg, str) for arg in config[key])):
            parser.error(f"{key} must be an argv array of strings")
    if not config["command"] or ("warmup_command" in config and not config["warmup_command"]):
        parser.error("workload commands must not be empty")
    if any(not math.isfinite(config[k]) or config[k] <= 0
           for k in ("sample_seconds", "settle_seconds", "timeout_seconds")):
        parser.error("timings must be finite and positive")
    try:
        modes = selected_modes(config)
    except ValueError as error:
        parser.error(str(error))
    if config.get("desktop") and "{socket}" not in " ".join(config["desktop"]):
        parser.error("desktop command must attach to {socket}")
    if any(arg.lstrip("-").split("=", 1)[0] in ("db", "socket")
           for arg in config.get("core_args", [])):
        parser.error("harness owns collector socket and database")
    args.output.mkdir(mode=0o700, parents=True, exist_ok=False)
    metadata = dict(config=config, system=platform.system(), release=platform.release(),
                    machine=platform.machine(), logical_cpus=os.cpu_count(),
                    jdk_version=subprocess.run([config["jdk"], "-version"],
                                               capture_output=True, text=True, check=True).stderr,
                    source_commit=capture(["git", "rev-parse", "HEAD"]),
                    source_dirty=bool(capture(["git", "status", "--porcelain"])),
                    binary_sha256={key: hashlib.sha256(Path(config[key]).read_bytes()).hexdigest()
                                   for key in ("core", "cli")})
    (args.output / "manifest.json").write_text(json.dumps(metadata, indent=2) + "\n")
    runs = []
    for iteration in range(config["warmups"] + config["repetitions"]):
        warmup = iteration < config["warmups"]
        # Rotate order to reduce systematic cache/thermal bias; retain order in raw results.
        order = modes[iteration % len(modes):] + modes[:iteration % len(modes)]
        for mode in order:
            directory = args.output / f"{iteration:03d}-{mode}"
            directory.mkdir()
            command = config.get("warmup_command", config["command"]) if warmup else config["command"]
            run = run_once(config, mode, directory, command)
            run.update(warmup=warmup, repetition=iteration - config["warmups"] + 1)
            (directory / "run.json").write_text(json.dumps(run, indent=2) + "\n")
            runs.append(run)
            if run["exit_code"] != 0:
                raise RuntimeError(f"{mode} workload failed; see {directory}")
    measured = [r for r in runs if not r["warmup"]]
    summary = dict(status="measurement_only", comparisons=comparisons(measured),
                   duration_seconds={mode: stats(r["seconds"] for r in measured if r["mode"] == mode)
                                     for mode in modes},
                   release_budget=None, runs=measured)
    (args.output / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")


if __name__ == "__main__":
    main()
