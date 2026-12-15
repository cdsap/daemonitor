"""Fail-closed checks for Store profiles, signed bundles and installer payloads."""
import datetime
import pathlib
import plistlib
import re
import shutil
import stat
import subprocess
import sys
import tempfile

BUNDLE_ID = "io.github.cdsap.daemonitor"
RUNTIME_ID = BUNDLE_ID + ".runtime"
TEAM_KEY = "com.apple.developer.team-identifier"
APP_KEY = "com.apple.application-identifier"
SANDBOX = "com.apple.security.app-sandbox"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def command(*args):
    # Tool diagnostics can contain profile/identity details. Never echo them to CI.
    result = subprocess.run(args, capture_output=True)
    require(result.returncode == 0, f"{args[0]} verification failed (details withheld)")
    return result.stdout


def check_profile(profile, team, bundle_id):
    require(profile.get("TeamIdentifier") == [team], "Profile team mismatch")
    require(profile.get("Platform") == ["OSX"], "Expected macOS profile")
    require(profile.get("ExpirationDate", datetime.datetime.min) > datetime.datetime.now(datetime.timezone.utc).replace(tzinfo=None),
            "Profile expired")
    require(not profile.get("ProvisionedDevices") and not profile.get("ProvisionsAllDevices"),
            "Expected Store distribution profile")
    entitlements = profile.get("Entitlements", {})
    require(entitlements.get(APP_KEY) == f"{team}.{bundle_id}", "Profile app ID mismatch")
    require(entitlements.get(TEAM_KEY) == team, "Profile entitlement team mismatch")
    require(not entitlements.get("get-task-allow"), "Development profile rejected")


def prepare(directory, team):
    require(re.fullmatch(r"[A-Z0-9]{10}", team), "Invalid team ID")
    for name, bundle_id in (("app", BUNDLE_ID), ("runtime", RUNTIME_ID)):
        profile = plistlib.loads(command("security", "cms", "-D", "-i", str(directory / f"{name}.provisionprofile")))
        check_profile(profile, team, bundle_id)
        # jpackage copies --app-content verbatim. codesign recognizes this basename.
        embedded = directory / name / "embedded.provisionprofile"
        embedded.parent.mkdir(exist_ok=True)
        shutil.copyfile(directory / f"{name}.provisionprofile", embedded)
        template = "app-store.entitlements" if name == "app" else "app-store-runtime.entitlements"
        with open(pathlib.Path("packaging/macos") / template, "rb") as source:
            entitlements = plistlib.load(source)
        entitlements.update({TEAM_KEY: team, APP_KEY: f"{team}.{bundle_id}"})
        with open(directory / f"{name}.entitlements", "wb") as target:
            plistlib.dump(entitlements, target)


def check_entitlements(actual, expected):
    require(actual == expected, "Signed entitlements differ from reviewed entitlement set")
    require(actual.get(SANDBOX) is True, "Missing App Sandbox entitlement")


def verify_bundle(app, directory, team, version, build):
    with open(app / "Contents/Info.plist", "rb") as source:
        info = plistlib.load(source)
    require(info.get("CFBundleIdentifier") == BUNDLE_ID, "Bundle ID mismatch")
    require(info.get("CFBundleShortVersionString") == version, "Marketing version mismatch")
    require(info.get("CFBundleVersion") == build, "Build version mismatch")
    require(info.get("LSMinimumSystemVersion") == "12.0", "Expected Store deployment target 12.0")
    require(b"com.apple.quarantine" not in command("xattr", "-rs", str(app)),
            "Quarantine attribute found in installer payload")
    command("codesign", "--verify", "--deep", "--strict", str(app))
    runtime = app / "Contents/runtime"
    runtime_info = plistlib.loads((runtime / "Contents/Info.plist").read_bytes())
    require(runtime_info.get("CFBundleIdentifier") == RUNTIME_ID, "Runtime bundle ID mismatch")
    for name, bundle, bundle_id in (("app", app, BUNDLE_ID), ("runtime", runtime, RUNTIME_ID)):
        profile_path = bundle / "Contents/embedded.provisionprofile"
        profile = plistlib.loads(command("security", "cms", "-D", "-i", str(profile_path)))
        check_profile(profile, team, bundle_id)
        with open(directory / f"{name}.entitlements", "rb") as source:
            expected = plistlib.load(source)
        data = command("codesign", "-d", "--entitlements", ":-", str(bundle))
        if name == "runtime":
            require(not data or not plistlib.loads(data), "Runtime library has entitlements")
        else:
            check_entitlements(plistlib.loads(data), expected)
    # Verify each Mach-O, including dylibs and the Go helper, under Apple's trust anchor.
    helper = app / "Contents/MacOS/daemonitor-cored"
    require(list(app.rglob("daemonitor-cored")) == [helper] and helper.is_file()
            and not helper.is_symlink() and helper.stat().st_mode & 0o111,
            "Expected a single executable cored helper in Contents/MacOS")
    helper_verified = False
    for path in app.rglob("*"):
        if not path.is_file() or path.is_symlink():
            continue
        kind = command("file", "-b", str(path)).decode()
        if "Mach-O" not in kind:
            continue
        command("codesign", "--verify", "--strict", "-R",
                f'=anchor apple generic and certificate leaf[subject.OU] = "{team}"', str(path))
        if "executable" in kind:
            entitlements = plistlib.loads(command("codesign", "-d", "--entitlements", ":-", str(path)))
            require(entitlements.get(SANDBOX) is True, "Nested executable missing sandbox")
            require(not entitlements.get("get-task-allow"), "Debug entitlement rejected")
            if path != app / "Contents/MacOS" / info.get("CFBundleExecutable", "Daemonitor"):
                require(APP_KEY not in entitlements, f"Unprofiled executable has an application identifier: {path}")
            if path == helper:
                check_entitlements(entitlements, {SANDBOX: True, "com.apple.security.inherit": True})
                helper_verified = True
    require(helper_verified, "Expected a signed Mach-O cored executable")


def verify_permissions(bom):
    for entry in command("lsbom", str(bom)).decode().splitlines():
        name, raw_mode, *_ = entry.split("\t")
        mode = int(raw_mode, 8)
        if stat.S_ISREG(mode) or stat.S_ISDIR(mode):
            required = 0o005 if stat.S_ISDIR(mode) or mode & 0o100 else 0o004
            require(mode & required == required, f"Installer payload inaccessible to ordinary users: {name}")


def verify_pkg(pkg, directory, team, version, build):
    signature = command("pkgutil", "--check-signature", str(pkg)).decode()
    # pkgutil on macOS 26 labels Apple-issued Store installers "(Development)".
    # Require a successful trust check AND the Store certificate as the leaf.
    status = re.search(r"^ *Status: (.+)$", signature, re.M)
    require(status and status[1].strip() in {
        "signed by a certificate trusted by macOS",
        "signed by a developer certificate issued by Apple (Development)",
    }, "Installer signature is not trusted")
    require(re.search(rf"^ *1\. 3rd Party Mac Developer Installer: .+ \({re.escape(team)}\) *$",
                      signature, re.M), "Expected Store installer certificate and team")
    with tempfile.TemporaryDirectory(dir=directory) as temporary:
        payload = pathlib.Path(temporary) / "expanded"
        command("pkgutil", "--expand-full", str(pkg), str(payload))
        manifests = list(payload.glob("*.pkg/Bom"))
        require(manifests, "Missing installer bill of materials")
        for manifest in manifests:
            verify_permissions(manifest)
        apps = list(payload.rglob("Daemonitor.app"))
        require(len(apps) == 1, "Expected exactly one installer app payload")
        verify_bundle(apps[0], directory, team, version, build)


if __name__ == "__main__":
    try:
        operation, directory, team, *arguments = sys.argv[1:]
        directory = pathlib.Path(directory)
        if operation == "prepare":
            prepare(directory, team)
        elif operation == "verify":
            pkg, version, build = arguments
            verify_pkg(pathlib.Path(pkg), directory, team, version, build)
        else:
            raise ValueError("Unknown Store verification operation")
    except (ValueError, OSError, plistlib.InvalidFileException):
        sys.exit("Store verification failed; inspect privately on the restricted runner. No diagnostics exported.")
