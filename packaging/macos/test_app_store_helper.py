import importlib.util
from pathlib import Path
import plistlib
import subprocess
import sys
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
        (self.runtime / "Contents/MacOS").mkdir(parents=True)
        (self.runtime / "Contents/Info.plist").write_bytes(plistlib.dumps({
            "CFBundleIdentifier": "vendor.fixture", "CFBundleExecutable": "fixture",
            "CFBundlePackageType": "BNDL",
        }))
        self.host_entitlements = {"com.apple.security.app-sandbox": True}

    def inspection(self, path, **kwargs):
        if kwargs.get("expected_id"):
            return "TEAM", "Apple Distribution: Example (TEAM)", {}
        entitlements = helper.HELPER_ENTITLEMENTS if path == self.child else self.host_entitlements
        return "TEAM", "Apple Distribution: Example (TEAM)", entitlements

    @unittest.skipUnless(sys.platform == "darwin", "Requires macOS extended attributes")
    def test_removes_quarantine_from_staged_profile(self):
        profile = self.app / "Contents/embedded.provisionprofile"
        profile.write_bytes(b"fixture")
        subprocess.run(["xattr", "-w", "com.apple.quarantine", "0081;00000000;fixture;", profile], check=True)
        with patch.object(helper, "inspect", side_effect=self.inspection), patch.object(helper, "codesign"):
            helper.finalize(self.app)
        self.assertNotIn(b"com.apple.quarantine", subprocess.check_output(["xattr", profile]))
        self.assertEqual(profile.read_bytes(), b"fixture")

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
        self.assertEqual(self.runtime, calls[1][-1])
        self.assertEqual(self.app, calls[2][-1])
        self.assertEqual(("--verify", "--deep", "--strict", self.app), calls[3])
        self.assertNotIn("--deep", calls[0])
        self.assertNotIn("--deep", calls[1])
        self.assertEqual(calls[0][2], calls[1][2])

    @unittest.skipUnless(sys.platform == "darwin", "Requires macOS codesign")
    def test_real_adhoc_reseal_preserves_host_and_helper_rights(self):
        # Use a disposable Mach-O fixture. Only the team identity is simulated.
        host = self.child.parent / "Fixture"
        host.parent.mkdir()
        subprocess.run(["cc", "-x", "c", "-", "-o", str(host)],
                       input=b"int main(void) { return 0; }", check=True)
        self.source.write_bytes(host.read_bytes())
        (self.app / "Contents/Info.plist").write_bytes(plistlib.dumps({
            "CFBundleExecutable": "Fixture", "CFBundlePackageType": "APPL",
            "CFBundleIdentifier": "io.github.cdsap.fixture",
        }))
        rights = {**self.host_entitlements, "com.apple.security.files.user-selected.read-only": True}
        plist = self.app.parent / "fixture.plist"
        plist.write_bytes(plistlib.dumps(rights))
        executable = self.runtime / "Contents/MacOS/fixture"
        subprocess.run(["cc", "-dynamiclib", "-x", "c", "-", "-o", str(executable)],
                       input=b"int fixture(void) { return 0; }", check=True)
        helper.codesign("--force", "--sign", "-", self.runtime)
        (self.app.parent / "app.entitlements").write_bytes(plist.read_bytes())
        (self.app.parent / "runtime.entitlements").write_bytes(plist.read_bytes())
        helper.codesign("--force", "--sign", "-", "--entitlements", plist, self.app)

        def inspect(path, **kwargs):
            if kwargs.get("expected_id"):
                details = helper.codesign("--display", "--verbose=4", path).stderr.decode()
                self.assertIn("Identifier=io.github.cdsap.daemonitor.runtime", details.splitlines())
            helper.codesign("--verify", "--strict", path)
            data = helper.codesign("--display", "--entitlements", ":-", path).stdout
            return "TEAM", "-", plistlib.loads(data) if data else {}

        # Ad hoc signing has no keychain. Exercise the production reseal flags.
        real_codesign = helper.codesign

        def adhoc_codesign(*args):
            if "--keychain" in args:
                index = args.index("--keychain")
                args = args[:index] + args[index + 2:]
            return real_codesign(*args)

        with patch.object(helper, "inspect", side_effect=inspect), patch.object(helper, "codesign", side_effect=adhoc_codesign):
            helper.finalize(self.app, store_files=self.app.parent, keychain="fixture")
        self.assertEqual({}, inspect(self.runtime)[2])
        self.assertEqual(rights, inspect(self.app)[2])
        self.assertEqual(helper.HELPER_ENTITLEMENTS, inspect(self.child)[2])

    def test_prepared_rights_mismatch_fails_before_relocation(self):
        (self.app.parent / "app.entitlements").write_bytes(plistlib.dumps({}))
        with patch.object(helper, "inspect", side_effect=self.inspection):
            with self.assertRaisesRegex(RuntimeError, "prepared Store entitlements"):
                helper.finalize(self.app, store_files=self.app.parent, keychain="fixture")
        self.assertTrue(self.source.is_file())

    def test_mismatched_runtime_team_fails_before_mutating_bundle(self):
        with patch.object(helper, "inspect", side_effect=[self.inspection(self.app), ("OTHER", "other", self.host_entitlements)]):
            with self.assertRaisesRegex(RuntimeError, "matching team"):
                helper.finalize(self.app)
        self.assertTrue(self.source.is_file())
        self.assertFalse(self.child.exists())

    def test_child_extra_entitlements_fail_verification(self):
        def inspect(path, **kwargs):
            team, identity, entitlements = self.inspection(path, **kwargs)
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
