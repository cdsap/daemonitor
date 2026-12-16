import datetime
import importlib.util
import os
from pathlib import Path
import plistlib
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("store", Path(__file__).with_name("mac-app-store-verify.py"))
store = importlib.util.module_from_spec(spec)
spec.loader.exec_module(store)
TEAM = "ABCDEFGHIJ"


def profile(bundle=store.BUNDLE_ID):
    return {
        "TeamIdentifier": [TEAM], "Platform": ["OSX"],
        "ExpirationDate": datetime.datetime.now() + datetime.timedelta(days=1),
        "Entitlements": {store.APP_KEY: f"{TEAM}.{bundle}", store.TEAM_KEY: TEAM},
    }


class MacAppStoreVerificationTest(unittest.TestCase):
    def test_matching_app_and_runtime_profiles(self):
        for bundle in (store.BUNDLE_ID, store.RUNTIME_ID):
            store.check_profile(profile(bundle), TEAM, bundle)

    def test_rejects_wrong_team_bundle_expired_development_and_device_profiles(self):
        mutations = [
            lambda p: p.update(TeamIdentifier=["OTHERTEAM1"]),
            lambda p: p.update(Platform=["iOS"]),
            lambda p: p.update(ExpirationDate=datetime.datetime(2000, 1, 1)),
            lambda p: p.update(ProvisionedDevices=["device"]),
            lambda p: p.update(ProvisionsAllDevices=True),
            lambda p: p["Entitlements"].update({store.APP_KEY: f"{TEAM}.*"}),
            lambda p: p["Entitlements"].update({store.TEAM_KEY: "OTHERTEAM1"}),
            lambda p: p["Entitlements"].update({"get-task-allow": True}),
        ]
        for mutate in mutations:
            with self.subTest(mutation=mutate):
                value = profile()
                mutate(value)
                with self.assertRaises(ValueError):
                    store.check_profile(value, TEAM, store.BUNDLE_ID)

    def test_entitlements_require_sandbox_and_exact_reviewed_keys(self):
        expected = {store.SANDBOX: True, store.TEAM_KEY: TEAM}
        store.check_entitlements(dict(expected), expected)
        for value in ({}, {**expected, "get-task-allow": True}, {**expected, store.SANDBOX: False}):
            with self.assertRaises(ValueError):
                store.check_entitlements(value, expected)
        with self.assertRaises(ValueError):
            store.check_entitlements({}, {})

    def test_failed_tools_never_echo_raw_diagnostics(self):
        with patch.object(store.subprocess, "run") as run:
            run.return_value.returncode = 1
            run.return_value.stderr = b"private signing details"
            with self.assertRaisesRegex(ValueError, "details withheld") as error:
                store.command("codesign", "--verify", "app")
            self.assertNotIn("private signing", str(error.exception))

    def test_wrong_installer_identity_stops_before_payload_inspection(self):
        trusted = b"Status: signed by a certificate trusted by macOS\n"
        for signature in (b"unsigned",
                          b"Status: signed by a developer certificate issued by Apple (Development)\n"
                          b"1. Apple Development: Fixture (ABCDEFGHIJ)\n2. 3rd Party Mac Developer Installer: Fixture (ABCDEFGHIJ)", trusted + b"Developer ID Installer: Example (ABCDEFGHIJ)",
                          trusted + b"1. 3rd Party Mac Developer Installer: Example (OTHERTEAM1)",
                          b"Status: untrusted\n1. 3rd Party Mac Developer Installer: Example (ABCDEFGHIJ)"):
            with patch.object(store, "command", return_value=signature) as command:
                with self.assertRaises(ValueError):
                    store.verify_pkg(Path("app.pkg"), Path("."), TEAM, "1.5.0", "1")
                self.assertEqual(command.call_count, 1)

    def test_root_only_payload_is_rejected(self):
        for mode in ("40700", "100600", "100700"):
            with patch.object(store, "command", return_value=f"./file\t{mode}\t0/0".encode()):
                with self.assertRaisesRegex(ValueError, "inaccessible"):
                    store.verify_permissions(Path("Bom"))

    def test_bundle_version_mismatch_stops_before_signature_checks(self):
        with tempfile.TemporaryDirectory() as temporary:
            app = Path(temporary) / "Daemonitor.app"
            (app / "Contents").mkdir(parents=True)
            info = {"CFBundleIdentifier": store.BUNDLE_ID, "CFBundleShortVersionString": "1.5.0",
                    "CFBundleVersion": "1", "LSMinimumSystemVersion": "12.0"}
            for key in info:
                bad = dict(info)
                bad[key] = "wrong"
                with open(app / "Contents/Info.plist", "wb") as target:
                    plistlib.dump(bad, target)
                with patch.object(store, "command") as command:
                    with self.assertRaises(ValueError):
                        store.verify_bundle(app, Path(temporary), TEAM, "1.5.0", "1")
                    command.assert_not_called()

    def test_prepared_profiles_survive_finalization_and_installer_verification(self):
        # Exercise all three stages together, substituting only the macOS tools.
        script = Path(__file__).resolve().parents[1] / "packaging/macos/finalize-app-store-helper.py"
        spec = importlib.util.spec_from_file_location("finalizer", script)
        finalizer = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(finalizer)
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary).resolve()
            app = directory / "Daemonitor.app"
            runtime = app / "Contents/runtime"
            (runtime / "Contents").mkdir(parents=True)
            (runtime / "Contents/Info.plist").write_bytes(plistlib.dumps({"CFBundleIdentifier": "vendor.fixture"}))
            spawn = runtime / "Contents/Home/lib/jspawnhelper"
            spawn.parent.mkdir(parents=True)
            spawn.write_bytes(b"fixture")
            spawn.chmod(0o700)
            resource = app / "Contents/app/resources/daemonitor-cored"
            resource.parent.mkdir(parents=True)
            resource.write_bytes(b"fixture")
            child = app / "Contents/MacOS/daemonitor-cored"
            keychain = str(directory / "isolated.keychain-db")
            (app / "Contents/Info.plist").write_bytes(plistlib.dumps({
                "CFBundleIdentifier": store.BUNDLE_ID,
                "CFBundleShortVersionString": "1.5.0", "CFBundleVersion": "1", "LSMinimumSystemVersion": "12.0",
            }))
            rights = {}

            def tool(*args):
                if args[0] == "security":
                    bundle = store.RUNTIME_ID if "runtime" in args[-1] else store.BUNDLE_ID
                    return plistlib.dumps(profile(bundle))
                if args[0] == "pkgutil":
                    if args[1] == "--check-signature":
                        return (f"Status: signed by a certificate trusted by macOS\n"
                                f"1. 3rd Party Mac Developer Installer: Fixture ({TEAM})").encode()
                    component = Path(args[-1]) / "fixture.pkg"
                    shutil.copytree(app, component / app.name)
                    (component / "Bom").touch()
                if args[0] == "file":
                    return b"Mach-O 64-bit executable" if Path(args[-1]).name in (child.name, spawn.name) else b"data"
                if "--entitlements" in args:
                    return plistlib.dumps(rights[Path(args[-1]).name])
                return b""

            def sign(*args):
                if "--force" in args:
                    self.assertEqual(args[args.index("--keychain") + 1], keychain)
                    if args[-1] == runtime:
                        self.assertNotIn("--entitlements", args)
                        rights[runtime.name] = {}
                        return
                    source = Path(args[args.index("--entitlements") + 1])
                    rights[args[-1].name] = plistlib.loads(source.read_bytes())

            def inspect(path, **kwargs):
                return TEAM, "Apple Distribution: Fixture", rights[path.name]

            with patch.object(store, "command", side_effect=tool):
                for name in ("app", "runtime"):
                    (directory / f"{name}.provisionprofile").write_bytes(name.encode())
                store.prepare(directory, TEAM)
                for name in ("app", "runtime"):
                    self.assertEqual((directory / name / "embedded.provisionprofile").read_bytes(), name.encode())
                for name, bundle in (("app", app), ("runtime", runtime)):
                    rights[bundle.name] = plistlib.loads((directory / f"{name}.entitlements").read_bytes())
                with patch.object(finalizer, "codesign", side_effect=sign), patch.object(finalizer, "inspect", side_effect=inspect):
                    finalizer.finalize(app, store_files=directory, keychain=keychain)
                self.assertEqual(rights[app.name][store.APP_KEY], f"{TEAM}.{store.BUNDLE_ID}")
                self.assertEqual(rights[app.name][store.TEAM_KEY], TEAM)
                pkg = directory / "fixture.pkg"
                store.verify_pkg(pkg, directory, TEAM, "1.5.0", "1")
                rights[runtime.name] = rights[app.name]
                with self.assertRaisesRegex(ValueError, "library has entitlements"):
                    store.verify_pkg(pkg, directory, TEAM, "1.5.0", "1")
                rights[runtime.name] = {}
                self.assertEqual(spawn.stat().st_mode & 0o777, 0o755)
                self.assertEqual(rights[spawn.name], finalizer.HELPER_ENTITLEMENTS)
                rights[spawn.name] = rights[app.name]
                with self.assertRaisesRegex(ValueError, "Unprofiled executable"):
                    store.verify_pkg(pkg, directory, TEAM, "1.5.0", "1")
                rights[spawn.name] = finalizer.HELPER_ENTITLEMENTS
                info = runtime / "Contents/Info.plist"
                original = info.read_bytes()
                self.assertEqual(plistlib.loads(original)["CFBundleIdentifier"], "io.github.cdsap.daemonitor.runtime")
                info.write_bytes(plistlib.dumps({"CFBundleIdentifier": "vendor.fixture"}))
                with self.assertRaisesRegex(ValueError, "Runtime bundle ID mismatch"):
                    store.verify_pkg(pkg, directory, TEAM, "1.5.0", "1")
                info.write_bytes(original)
                for invalid in ({store.SANDBOX: True}, {**finalizer.HELPER_ENTITLEMENTS, "extra": True}):
                    rights[child.name] = invalid
                    with self.assertRaisesRegex(ValueError, "entitlements differ"):
                        store.verify_pkg(pkg, directory, TEAM, "1.5.0", "1")
                rights[child.name] = finalizer.HELPER_ENTITLEMENTS
                resource.write_bytes(b"duplicate")
                with self.assertRaisesRegex(ValueError, "single executable"):
                    store.verify_pkg(pkg, directory, TEAM, "1.5.0", "1")

    def test_nested_helper_must_be_signed_and_sandboxed(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            app = directory / "Daemonitor.app"
            runtime = app / "Contents/runtime"
            (runtime / "Contents").mkdir(parents=True)
            (runtime / "Contents/Info.plist").write_bytes(plistlib.dumps({"CFBundleIdentifier": store.RUNTIME_ID}))
            helper = app / "Contents/MacOS/daemonitor-cored"
            helper.parent.mkdir()
            helper.write_bytes(b"synthetic Mach-O fixture")
            helper.chmod(0o755)
            with open(app / "Contents/Info.plist", "wb") as target:
                plistlib.dump({"CFBundleIdentifier": store.BUNDLE_ID,
                              "CFBundleShortVersionString": "1.5.0", "CFBundleVersion": "1", "LSMinimumSystemVersion": "12.0"}, target)
            for name in ("app", "runtime"):
                with open(directory / f"{name}.entitlements", "wb") as target:
                    plistlib.dump({store.SANDBOX: True}, target)

            def tool(*args):
                if args[0] == "security":
                    return plistlib.dumps(profile(store.RUNTIME_ID if "runtime" in args[-1] else store.BUNDLE_ID))
                if args[0] == "file":
                    return b"Mach-O 64-bit executable" if args[-1] == str(helper) else b"data"
                if "--entitlements" in args:
                    if args[-1] == str(runtime):
                        return b""
                    if args[-1] == str(helper):
                        return plistlib.dumps({store.SANDBOX: sandboxed, "com.apple.security.inherit": True})
                    return plistlib.dumps({store.SANDBOX: True})
                if "-R" in args:
                    # Without the leading equal sign codesign looks for a file.
                    self.assertEqual(args[args.index("-R") + 1],
                                     f'=anchor apple generic and certificate leaf[subject.OU] = "{TEAM}"')
                if args[-1] == str(helper) and not signed:
                    raise ValueError("Unsigned helper")
                return b""

            for signed, sandboxed in ((True, True), (False, True), (True, False)):
                with self.subTest(signed=signed, sandboxed=sandboxed), patch.object(store, "command", side_effect=tool):
                    if signed and sandboxed:
                        store.verify_bundle(app, directory, TEAM, "1.5.0", "1")
                    else:
                        with self.assertRaises(ValueError):
                            store.verify_bundle(app, directory, TEAM, "1.5.0", "1")


@unittest.skipUnless(os.name == "posix", "Store signing script requires a POSIX shell")
class MacAppStoreReleaseGateTest(unittest.TestCase):
    def release(self, authorized="false", fail_validation=False):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            tools = root / "tools"
            tools.mkdir()
            trace = root / "trace"
            trace.touch()
            fake = tools / "fake"
            fake.write_text('''#!/bin/bash
set -eu
name=$(basename "$0")
echo "$name ${1:-}" >> "$RELEASE_TEST_TRACE"
echo 'private-test-diagnostic' >&2
case "$name" in
  openssl) echo synthetic-keychain-password ;;
  xcrun)
    if [[ "$*" == *--validate-app* && "$RELEASE_TEST_FAIL" == true ]]; then exit 1; fi ;;
esac
''')
            fake.chmod(0o700)
            for name in ("security", "openssl", "python3", "xcrun"):
                (tools / name).symlink_to(fake)
            (root / "scripts").mkdir()
            shutil.copy(Path(__file__).with_name("mac-app-store-release.sh"), root / "scripts/release.sh")
            gradle = root / "gradlew"
            gradle.write_text('''#!/bin/bash
set -eu
if [[ "$*" == *printNativePackageVersion* ]]; then echo 1.5.0; else
  mkdir -p build/compose/binaries/main/pkg
  echo synthetic-package > build/compose/binaries/main/pkg/Daemonitor.pkg
fi
''')
            gradle.chmod(0o700)
            env = dict(os.environ, PATH=str(tools) + os.pathsep + os.environ["PATH"],
                       RELEASE_TEST_TRACE=str(trace), RELEASE_TEST_FAIL=str(fail_validation).lower(),
                       RUNNER_TEMP=str(root / "runner"), DAEMONITOR_STORE_BUILD="1", STORE_TEAM_ID=TEAM,
                       STORE_CERTIFICATES_BASE64="dGVzdA==", STORE_CERTIFICATES_PASSWORD="test-password",
                       STORE_IDENTITY="test-identity", STORE_APP_PROFILE_BASE64="dGVzdA==",
                       STORE_RUNTIME_PROFILE_BASE64="dGVzdA==", STORE_API_KEY_ID="TESTKEY",
                       STORE_API_ISSUER="test-issuer", STORE_API_PRIVATE_KEY_BASE64="dGVzdA==")
            if authorized is not None:
                env["STORE_AUTHORIZE_UPLOAD"] = authorized
            else:
                env.pop("STORE_AUTHORIZE_UPLOAD", None)
            result = subprocess.run(["bash", "scripts/release.sh"], cwd=root, env=env,
                                    capture_output=True, text=True)
            self.assertFalse((root / "runner/daemonitor-store").exists())
            self.assertFalse((root / "build/compose").exists())
            self.assertNotIn("private-test-diagnostic", result.stdout + result.stderr)
            return result, trace.read_text()

    def test_upload_requires_explicit_true(self):
        for authorization in (None, "false", "TRUE", "yes"):
            with self.subTest(authorization=authorization):
                result, trace = self.release(authorization)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn("xcrun altool", trace)
                self.assertNotIn("upload accepted", result.stdout)

    def test_authorized_upload_follows_successful_validation(self):
        result, trace = self.release("true")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Apple upload accepted", result.stdout)
        self.assertEqual(trace.count("xcrun altool"), 2)

    def test_validation_failure_blocks_authorized_upload_and_cleans_material(self):
        result, trace = self.release("true", fail_validation=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(trace.count("xcrun altool"), 1)
        self.assertNotIn("upload accepted", result.stdout)


if __name__ == "__main__":
    unittest.main()
