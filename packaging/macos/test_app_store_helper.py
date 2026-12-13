import importlib.util
from pathlib import Path
import plistlib
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("helper", Path(__file__).with_name("finalize-app-store-helper.py"))
helper = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helper)


class AppStoreHelperPackagingTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.app = Path(self.temp.name).resolve() / "Installed App.app"
        self.source = self.app / "Contents/app/resources/daemonitor-cored"
        self.source.parent.mkdir(parents=True)
        self.source.write_bytes(b"helper executable")
        self.child = self.app / "Contents/MacOS/daemonitor-cored"
        self.runtime = self.app / "Contents/runtime"
        self.runtime.mkdir()
        self.host_entitlements = {"com.apple.security.app-sandbox": True}

    def inspection(self, path):
        entitlements = helper.HELPER_ENTITLEMENTS if path == self.child else self.host_entitlements
        return "TEAM", "Apple Distribution: Example (TEAM)", entitlements

    def test_relocates_before_signing_child_then_host_and_verifies(self):
        calls = []

        def codesign(*args):
            self.assertTrue(self.child.is_file())
            self.assertFalse(self.source.exists())
            calls.append(args)

        with patch.object(helper, "inspect", side_effect=self.inspection), patch.object(helper, "codesign", side_effect=codesign):
            helper.finalize(self.app)
        self.assertEqual(b"helper executable", self.child.read_bytes())
        self.assertTrue(self.child.stat().st_mode & 0o111)
        self.assertEqual(self.child, calls[0][-1])
        self.assertEqual(self.app, calls[1][-1])
        self.assertEqual(("--verify", "--deep", "--strict", self.app), calls[2])
        self.assertNotIn("--deep", calls[0])
        self.assertNotIn("--deep", calls[1])
        self.assertEqual(calls[0][2], calls[1][2])

    def test_mismatched_runtime_team_fails_before_mutating_bundle(self):
        with patch.object(helper, "inspect", side_effect=[self.inspection(self.app), ("OTHER", "other", self.host_entitlements)]):
            with self.assertRaisesRegex(RuntimeError, "matching team"):
                helper.finalize(self.app)
        self.assertTrue(self.source.is_file())
        self.assertFalse(self.child.exists())

    def test_child_extra_entitlements_fail_verification(self):
        def inspect(path):
            team, identity, entitlements = self.inspection(path)
            if path == self.child:
                entitlements = dict(entitlements, extra=True)
            return team, identity, entitlements
        with patch.object(helper, "inspect", side_effect=inspect), patch.object(helper, "codesign"):
            with self.assertRaisesRegex(RuntimeError, "inheritance entitlements"):
                helper.finalize(self.app)

    def test_missing_resource_or_symlink_cannot_be_packaged(self):
        self.source.unlink()
        with patch.object(helper, "inspect", side_effect=self.inspection):
            with self.assertRaisesRegex(RuntimeError, "resource helper"):
                helper.finalize(self.app)
        self.source.symlink_to(Path(__file__).resolve())
        with patch.object(helper, "inspect", side_effect=self.inspection):
            with self.assertRaisesRegex(RuntimeError, "resource helper"):
                helper.finalize(self.app)

    def test_child_entitlements_are_exactly_the_two_inheritance_keys(self):
        with Path(__file__).with_name("app-store-helper.entitlements").open("rb") as stream:
            self.assertEqual(helper.HELPER_ENTITLEMENTS, plistlib.load(stream))


if __name__ == "__main__":
    unittest.main()
