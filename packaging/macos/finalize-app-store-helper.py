#!/usr/bin/env python3
"""Finalize Compose's signed app image before jpackage consumes it for the installer."""
import argparse
import os
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile
import zipfile


CODESIGN = "/usr/bin/codesign"
RUNTIME_ID = "io.github.cdsap.daemonitor.runtime"
HELPER_ENTITLEMENTS = {
    "com.apple.security.app-sandbox": True,
    "com.apple.security.inherit": True,
}


def codesign(*arguments):
    return subprocess.run([CODESIGN, *map(str, arguments)], check=True, capture_output=True)


def inspect(path, *, expected_id=None):
    codesign("--verify", "--strict", path)
    details = codesign("--display", "--verbose=4", path).stderr.decode()
    fields = dict(line.split("=", 1) for line in details.splitlines() if "=" in line)
    if expected_id and fields.get("Identifier") != expected_id:
        raise RuntimeError("Runtime signature identifier mismatch")
    team = fields.get("TeamIdentifier")
    authority = fields.get("Authority")
    # codesign prints multiple Authority lines: the first is the signing identity.
    authority = next((line.removeprefix("Authority=") for line in details.splitlines()
                      if line.startswith("Authority=")), authority)
    if not team or team == "not set" or not authority:
        raise RuntimeError(f"{path}: a team signing identity is required (ad hoc is insufficient)")
    data = codesign("--display", "--entitlements", ":-", path).stdout
    entitlements = plistlib.loads(data) if data else {}
    print(f"{path}: TeamIdentifier={team}; entitlements={entitlements}")
    return team, authority, entitlements


def stage_libraries(contents, identity, keychain_args):
    # The Store image is arm64. Load JNI code from signed bundle paths at launch.
    jars = contents / "app"
    frameworks = contents / "Frameworks"
    frameworks.mkdir(exist_ok=True)
    for pattern, member in (
        ("sqlite-jdbc-*.jar", "org/sqlite/native/Mac/aarch64/libsqlitejdbc.dylib"),
        ("jna-[0-9]*.jar", "com/sun/jna/darwin-aarch64/libjnidispatch.jnilib"),
    ):
        archive, = jars.glob(pattern)
        library = frameworks / Path(member).name
        with zipfile.ZipFile(archive) as source:
            library.write_bytes(source.read(member))
        library.chmod(0o755)
        codesign("--force", "--sign", identity, *keychain_args, "--options", "runtime", library)
    bridge = frameworks / "libDaemonitorLogs.dylib"
    include = Path(os.environ["JAVA_HOME"]) / "include"
    subprocess.run(["/usr/bin/clang", "-fobjc-arc", "-framework", "AppKit", "-dynamiclib",
                    "-arch", "arm64", "-mmacosx-version-min=12.0", "-I", include, "-I", include / "darwin",
                    "-Wl,-install_name,@rpath/libDaemonitorLogs.dylib",
                    Path(__file__).with_name("GradleLogAccess.m"), Path(__file__).with_name("JvmAccess.m"), "-o", bridge], check=True)
    codesign("--force", "--sign", identity, *keychain_args, "--options", "runtime", bridge)
    config = jars / "Daemonitor.cfg"
    marker = "[JavaOptions]\n"
    text = config.read_text()
    if text.count(marker) != 1:
        raise RuntimeError("Expected one jpackage JavaOptions section")
    options = ("java-options=-Dorg.sqlite.lib.path=$APPDIR/../Frameworks\n"
               "java-options=-Djna.boot.library.path=$APPDIR/../Frameworks\n"
               "java-options=-Djna.nounpack=true\n")
    config.write_text(text.replace(marker, marker + options))


def finalize(app, *, store_files=None, keychain=None):
    app = Path(app).resolve(strict=True)
    contents = app / "Contents"
    source = contents / "app/resources/daemonitor-cored"
    helper = contents / "MacOS/daemonitor-cored"
    runtime = contents / "runtime"
    team, identity, host_entitlements = inspect(app)
    runtime_team, _, runtime_entitlements = inspect(runtime)
    if runtime_team != team:
        raise RuntimeError("Host and embedded runtime must have matching team identities")
    if source.is_symlink() or not source.is_file() or helper.exists() or helper.is_symlink():
        raise RuntimeError("Expected exactly one resource helper and an empty nested executable destination")
    if bool(store_files) != bool(keychain):
        raise RuntimeError("Store signing requires both generated files and an isolated keychain")
    if store_files:
        with (Path(store_files) / "app.entitlements").open("rb") as source_plist:
            if plistlib.load(source_plist) != host_entitlements:
                raise RuntimeError("Host entitlements differ from prepared Store entitlements")
        # macOS 15+ may omit entitlements from the initial libjli dylib signature.
        prepared = plistlib.loads((Path(store_files) / "runtime.entitlements").read_bytes())
        if runtime_entitlements and runtime_entitlements != prepared:
            raise RuntimeError("Runtime entitlements differ from prepared Store entitlements")
        runtime_entitlements = prepared
    if any(entitlements.get("com.apple.security.app-sandbox") is not True
           for entitlements in (host_entitlements, runtime_entitlements)):
        raise RuntimeError("Host and runtime must each enable app-sandbox")
    runtime_info = runtime / "Contents/Info.plist"
    info = plistlib.loads(runtime_info.read_bytes())
    info["CFBundleIdentifier"] = RUNTIME_ID
    keychain_args = ("--keychain", keychain) if keychain else ()
    if (contents / "app/Daemonitor.cfg").is_file():
        stage_libraries(contents, identity, keychain_args)
    helper.parent.mkdir(exist_ok=True)
    source.replace(helper)
    helper.chmod(helper.stat().st_mode | 0o111)
    entitlements = Path(__file__).with_name("app-store-helper.entitlements")
    codesign("--force", "--sign", identity, *keychain_args, "--options", "runtime", "--identifier",
             "io.github.cdsap.daemonitor.cored", "--entitlements", entitlements, helper)
    # jpackage gives this standalone executable the runtime bundle's app ID.
    spawn = runtime / "Contents/Home/lib/jspawnhelper"
    if spawn.is_file():
        codesign("--force", "--sign", identity, *keychain_args, "--options", "runtime",
                 "--entitlements", entitlements, spawn)
    # jpackage generates a vendor-prefixed runtime ID. Reseal the nested bundle
    # with the Store profile's ID before signing the enclosing app.
    with tempfile.TemporaryDirectory() as directory:
        runtime_info.write_bytes(plistlib.dumps(info))
        # libjli is a library loaded by the host, not an independent process.
        codesign("--force", "--sign", identity, *keychain_args, "--options", "runtime",
                 "--identifier", RUNTIME_ID, runtime)
        if inspect(runtime, expected_id=RUNTIME_ID) != (team, identity, {}):
            raise RuntimeError("Runtime must be signed without library entitlements")
        host_plist = Path(directory) / "host.entitlements"
        host_plist.write_bytes(plistlib.dumps(host_entitlements))
        codesign("--force", "--sign", identity, *keychain_args,
                 "--entitlements", host_plist, app)
    child_team, child_identity, child_entitlements = inspect(helper)
    final_team, final_identity, final_entitlements = inspect(app)
    if final_entitlements != host_entitlements:
        raise RuntimeError("Host entitlements changed during signing")
    if (child_team != team or final_team != team or child_identity != identity
            or final_identity != identity or child_entitlements != HELPER_ENTITLEMENTS):
        raise RuntimeError("Nested helper signature, team, or inheritance entitlements do not match")
    # Normalize only the public payload, leaving signing inputs private.
    for path in (app, *app.rglob("*")):
        if not path.is_symlink():
            mode = path.stat().st_mode
            path.chmod(0o755 if path.is_dir() or mode & 0o100 else 0o644)
    if sys.platform == "darwin":
        # Only the staged payload. Do not follow symlinks or modify downloaded originals.
        subprocess.run(["/usr/bin/xattr", "-drs", "com.apple.quarantine", app],
                       check=True, capture_output=True)
    codesign("--verify", "--deep", "--strict", app)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path)
    args = parser.parse_args()
    try:
        finalize(args.app, store_files=os.getenv("DAEMONITOR_STORE_FILES"),
                 keychain=os.getenv("DAEMONITOR_STORE_KEYCHAIN"))
    except (OSError, ValueError, RuntimeError, subprocess.CalledProcessError) as failure:
        if isinstance(failure, subprocess.CalledProcessError):
            print(failure.stderr.decode(errors="replace"), file=sys.stderr)
        parser.exit(1, f"App Store helper packaging failed: {failure}\n")
