"""Disposable live G1 comparison. Requires an explicit JDK; never searches user JVMs."""
import contextlib
import os
from pathlib import Path
import re
import select
import subprocess
import tempfile
import unittest


SOURCE = Path(__file__).with_name("HeapProbe.java")
EXPORT = "jdk.internal.jvmstat/sun.jvmstat.monitor=ALL-UNNAMED"


class HeapProbeTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.jdk = Path(os.environ["SPIKE_JAVA_HOME"])
        cls.workspace = tempfile.TemporaryDirectory(prefix="heap-902-")
        cls.root = Path(cls.workspace.name)
        try:
            subprocess.run([str(cls.jdk / "bin/javac"), "--add-exports", EXPORT,
                            "-d", str(cls.root), str(SOURCE)], check=True, timeout=30,
                           capture_output=True)
        except BaseException:
            cls.workspace.cleanup()
            raise

    @classmethod
    def tearDownClass(cls):
        cls.workspace.cleanup()

    def java(self, *args):
        return [str(self.jdk / "bin/java"), "--add-exports", EXPORT,
                "-cp", str(self.root), *args]

    def line(self, process):
        self.assertTrue(select.select([process.stdout], [], [], 10)[0], "fixture timed out")
        value = process.stdout.readline().strip()
        self.assertTrue(value, "fixture exited")
        return int(value)

    @contextlib.contextmanager
    def fixture(self, disabled=False):
        with tempfile.TemporaryDirectory(dir=self.root) as directory:
            # HotSpot uses TMPDIR on macOS. Isolate files to this fixture's directory.
            env = dict(os.environ, TMPDIR=directory + "/")
            flags = ["-XX:+UseG1GC", "-Xms128m", "-Xmx256m",
                     "-XX:PerfDataSamplingInterval=50"]
            if disabled:
                flags.append("-XX:-UsePerfData")
            process = subprocess.Popen(self.java(*flags, "HeapProbe", "fixture"),
                                       stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                       stderr=subprocess.DEVNULL, text=True, env=env)
            try:
                pid = self.line(process)
                # Only search our own empty, private temporary directory.
                matches = list(Path(directory).glob(f"hsperfdata_*/{pid}"))
                yield process, matches, env
            finally:
                process.stdin.close()
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)
                process.stdout.close()

    def probe(self, file):
        return subprocess.check_output(self.java("HeapProbe", "read", str(file)),
                                       text=True, timeout=10).strip()

    def direct(self, pid, env):
        output = subprocess.check_output([str(self.jdk / "bin/jcmd"), str(pid),
                                          "GC.heap_info"], text=True, timeout=10, env=env)
        match = re.search(r"garbage-first heap[^\n]*used (\d+)K", output)
        self.assertIsNotNone(match, "G1 Direct control unavailable")
        return int(match[1]) * 1024

    def test_g1_accuracy_and_availability(self):
        with self.fixture() as (process, files, env):
            self.assertEqual(len(files), 1, "enabled counter file missing; availability failure")
            for allocation in (8, 24, 48):
                with self.subTest(allocation_mib=allocation):
                    process.stdin.write(f"{allocation}\n")
                    process.stdin.flush()
                    reference = self.line(process)
                    perfdata = int(self.probe(files[0]))
                    tolerance = max(2 * 1024 * 1024, reference * 0.05)
                    print(f"allocation_mib={allocation} mxbean_bytes={reference} "
                          f"perfdata_bytes={perfdata}", flush=True)
                    self.assertLessEqual(abs(perfdata - reference), tolerance)

    def test_disabled_counters_are_missing(self):
        with self.fixture(disabled=True) as (process, files, env):
            self.assertEqual(files, [])
            process.stdin.write("8\n")
            process.stdin.flush()
            reference = self.line(process)
            self.assertGreater(reference, 0)
            self.assertEqual(self.probe(self.root / "absent-counter-file"), "missing")

    @unittest.skipIf(os.environ.get("SPIKE_DIRECT_CONTROL") == "0",
                     "Direct control explicitly disabled; no Direct parity claim")
    def test_direct_control_including_disabled_perfdata(self):
        for disabled in (False, True):
            with self.subTest(disabled_perfdata=disabled), self.fixture(disabled) as (process, _, env):
                process.stdin.write("8\n")
                process.stdin.flush()
                reference = self.line(process)
                direct = self.direct(process.pid, env)
                self.assertLessEqual(abs(direct - reference), max(2 * 1024 * 1024, reference * 0.05))

    def test_missing_is_not_zero(self):
        self.assertEqual(self.probe(self.root / "absent-counter-file"), "missing")


if __name__ == "__main__":
    unittest.main(verbosity=2)
