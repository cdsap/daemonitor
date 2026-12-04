import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class PluginPublicationTest(unittest.TestCase):
    def probe(self, status, version="0.1.3", exit_code=0):
        with tempfile.TemporaryDirectory() as temporary:
            curl = Path(temporary) / "curl"
            curl.write_text('#!/bin/sh\nprintf "%s" "$PROBE_HTTP_STATUS"\n'
                            'exit "$PROBE_CURL_EXIT"\n')
            curl.chmod(0o700)
            env = dict(os.environ, PATH=temporary + os.pathsep + os.environ["PATH"],
                       PROBE_HTTP_STATUS=str(status), PROBE_CURL_EXIT=str(exit_code))
            return subprocess.run(
                ["bash", str(Path(__file__).with_name("plugin-publication-needed.sh")), version],
                capture_output=True, text=True, env=env)

    def test_existing_version_is_not_published_again(self):
        result = self.probe(200)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout, "publish=false\n")

    def test_only_confirmed_absence_allows_publication(self):
        result = self.probe(404)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout, "publish=true\n")

    def test_unknown_http_status_does_not_allow_publication_or_skip(self):
        for status in (301, 403, 429, 500):
            with self.subTest(status=status):
                result = self.probe(status)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(result.stdout, "")

    def test_transport_error_does_not_allow_publication_or_skip(self):
        result = self.probe("000", exit_code=28)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, "")

    def test_version_cannot_change_the_marker_path_or_execute_shell(self):
        for version in ("", "../other", "0.1.3/other", "0.1.3$(exit 0)"):
            with self.subTest(version=version):
                result = self.probe(404, version)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(result.stdout, "")


if __name__ == "__main__":
    unittest.main()
