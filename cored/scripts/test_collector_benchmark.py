import importlib.util
import json
import os
from pathlib import Path
import socket
import sys
import tempfile
import unittest


spec = importlib.util.spec_from_file_location(
    "benchmark", Path(__file__).with_name("collector-benchmark.py"))
benchmark = importlib.util.module_from_spec(spec)
spec.loader.exec_module(benchmark)


class BenchmarkTest(unittest.TestCase):
    def test_mode_selection_keeps_comparisons_default_and_allows_one_soak(self):
        self.assertEqual(benchmark.selected_modes({}), ["off", "cli"])
        desktop = ["desktop", "--core-socket", "{socket}"]
        self.assertEqual(benchmark.selected_modes(dict(desktop=desktop)),
                         ["off", "cli", "desktop"])
        self.assertEqual(benchmark.selected_modes(dict(desktop=desktop, modes=["desktop"])),
                         ["desktop"])
        self.assertEqual(benchmark.selected_modes(dict(modes=["cli"])), ["cli"])

    def test_invalid_or_unconfigured_modes_are_rejected(self):
        for modes in ([], "cli", ["cli", "cli"], ["unknown"], ["desktop"], [None], [{}]):
            with self.subTest(modes=modes):
                with self.assertRaises(ValueError):
                    benchmark.selected_modes(dict(modes=modes))

    def test_bounded_statistics_preserve_missing_and_measured_zero(self):
        self.assertIsNone(benchmark.stats([]))
        self.assertEqual(benchmark.stats([0])["p95"], 0)
        result = benchmark.stats([1, 2, 3, 4, 100])
        self.assertEqual(result, dict(n=5, min=1, max=100, median=3,
                                     p95=100, mad=1))

    def test_poll_percentiles_count_each_observed_event_once(self):
        rows = [self.row(10, 0), self.row(10, 0), self.row(20, 8)]
        result = benchmark.summarize(rows)
        self.assertEqual(result["poll_ms"]["n"], 2)
        self.assertEqual(result["poll_ms"]["median"], 4)
        self.assertIsNone(result["write_ms"])
        self.assertEqual(result["freshness_ms"]["min"], 5)

    def test_counters_use_window_delta_and_do_not_hide_resets(self):
        first, last = self.row(10, 1), self.row(20, 2)
        first["self"]["metrics"]["probe_failure_total"] = 7
        last["self"]["metrics"]["probe_failure_total"] = 9
        self.assertEqual(benchmark.summarize([first, last])[
            "probe_failure_total_delta"], 2)
        last["self"]["metrics"]["probe_failure_total"] = 1
        self.assertIsNone(benchmark.summarize([first, last])[
            "probe_failure_total_delta"])

    def test_clock_skew_does_not_appear_as_fresh_sample(self):
        row = self.row(20, 1)
        row["wall_ms"] = 10
        result = benchmark.summarize([row])
        self.assertIsNone(result["freshness_ms"])
        self.assertEqual(result["clock_skew_samples"], 1)

    def test_cpu_time_parses_linux_and_macos_formats(self):
        self.assertEqual(benchmark.cpu_seconds("01:02.50"), 62.5)
        self.assertEqual(benchmark.cpu_seconds("1-02:03:04"), 93784)

    def test_matching_pairs_exclude_failed_workloads(self):
        rows = [dict(repetition=1, mode="off", seconds=10, exit_code=0),
                dict(repetition=1, mode="cli", seconds=12, exit_code=0),
                dict(repetition=2, mode="off", seconds=10, exit_code=1),
                dict(repetition=2, mode="cli", seconds=100, exit_code=0)]
        result = benchmark.comparisons(rows)
        self.assertEqual(result["cli"]["paired_duration_delta_pct"]["n"], 1)
        self.assertAlmostEqual(result["cli"]["paired_duration_delta_pct"]["max"], 20)
        self.assertEqual(result["cli"]["excluded_pairs"], 1)

    def test_standalone_soak_does_not_invent_a_comparison_baseline(self):
        rows = [dict(repetition=1, mode="desktop", seconds=10, exit_code=0)]
        self.assertEqual(benchmark.comparisons(rows), {})

    def test_off_duration_is_not_rounded_to_sample_interval(self):
        with tempfile.TemporaryDirectory() as temporary:
            result = benchmark.run_once(
                dict(cwd=temporary, sample_seconds=2, timeout_seconds=5),
                "off", Path(temporary), [sys.executable, "-c", "pass"])
            self.assertEqual(result["exit_code"], 0)
            self.assertLess(result["seconds"], 1.5)

    def test_timeout_stops_owned_workload_even_with_long_sample_interval(self):
        with tempfile.TemporaryDirectory() as temporary:
            pidfile = Path(temporary) / "pid"
            command = [sys.executable, "-c", "import os, time; "
                       f"open({str(pidfile)!r}, 'w').write(str(os.getpid())); time.sleep(20)"]
            with self.assertRaisesRegex(RuntimeError, "timeout_seconds"):
                benchmark.run_once(dict(cwd=temporary, sample_seconds=10, timeout_seconds=.5),
                                   "off", Path(temporary), command)
            with self.assertRaises(ProcessLookupError):
                os.kill(int(pidfile.read_text()), 0)

    def test_native_ipc_sampling_and_owned_process_cleanup(self):
        with tempfile.TemporaryDirectory(prefix="dmtest-") as temporary:
            root = Path(temporary)
            try:
                with socket.socket(socket.AF_UNIX) as probe:
                    probe.bind(str(root / "probe.sock"))
            except PermissionError:
                self.skipTest("sandbox prohibits Unix socket binding")
            core = root / "core"
            core.write_text(f"#!{sys.executable}\n" + '''
import http.server, json, os, socketserver, sys
from pathlib import Path
Path(sys.argv[sys.argv.index("-pid-file") + 1]).write_text(str(os.getpid()))
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        payload = {"metrics": {"last_poll_at_ms": 10, "poll_duration_ms": 0}}
        if self.path == "/v1/health":
            payload = {"process_sample_ready": True, "persistence_ready": True,
                       "process_sampled_at_ms": 10}
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(payload).encode())
    def log_message(self, *args): pass
socketserver.UnixStreamServer(sys.argv[sys.argv.index("-socket") + 1], Handler).serve_forever()
''')
            core.chmod(0o700)
            cli = root / "cli"
            cli.write_text(f"#!{sys.executable}\n" + '''
import subprocess, sys
sys.exit(subprocess.call(sys.argv[sys.argv.index("--") + 1:]))
''')
            cli.chmod(0o700)
            config = dict(core=str(core), cli=str(cli), cwd=temporary,
                          core_args=["-pid-file", str(root / "pid")],
                          settle_seconds=.01, sample_seconds=.02, timeout_seconds=5)
            result = benchmark.run_once(config, "cli", root,
                                        [sys.executable, "-c", "import time; time.sleep(.1)"])
            self.assertEqual(result["exit_code"], 0)
            self.assertEqual(result["telemetry"]["ipc_errors"], 0)
            self.assertEqual(result["telemetry"]["poll_ms"]["median"], 0)
            with self.assertRaises(ProcessLookupError):
                os.kill(int((root / "pid").read_text()), 0)
            self.assertGreater(len((root / "samples.jsonl").read_text().splitlines()), 1)
            desktop_receipt = root / "desktop.json"
            config["desktop"] = [sys.executable, "-c",
                "import json, os, sys, time; "
                "json.dump(dict(pid=os.getpid(), args=sys.argv[1:3]), open(sys.argv[3], 'w')); "
                "time.sleep(20)", "{socket}", "{db}", str(desktop_receipt)]
            result = benchmark.run_once(config, "desktop", root,
                                        [sys.executable, "-c", "import time; time.sleep(.2)"])
            self.assertEqual(result["exit_code"], 0)
            receipt = json.loads(desktop_receipt.read_text())
            endpoint, database = map(Path, receipt["args"])
            self.assertEqual(endpoint.name, "core.sock")
            self.assertEqual(database, endpoint.parent / "watcher.db")
            for pid in (receipt["pid"], int((root / "pid").read_text())):
                with self.assertRaises(ProcessLookupError):
                    os.kill(pid, 0)


    @staticmethod
    def row(stamp, duration):
        return {"wall_ms": stamp + 5, "self": {"metrics": {
            "last_poll_at_ms": stamp, "poll_duration_ms": duration}},
            "health": {"process_sampled_at_ms": stamp}}


if __name__ == "__main__":
    unittest.main()
