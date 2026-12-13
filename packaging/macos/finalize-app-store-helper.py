#!/usr/bin/env python3
"""Finalize Compose's signed app image before jpackage consumes it for the installer."""
import argparse
from pathlib import Path
import plistlib
import subprocess
import sys


CODESIGN = "/usr/bin/codesign"
HELPER_ENTITLEMENTS = {
    "com.apple.security.app-sandbox": True,
    "com.apple.security.inherit": True,
}


def codesign(*arguments):
    return subprocess.run([CODESIGN, *map(str, arguments)], check=True, capture_output=True)


def inspect(path):
    codesign("--verify", "--strict", path)
    details = codesign("--display", "--verbose=4", path).stderr.decode()
    fields = dict(line.split("=", 1) for line in details.splitlines() if "=" in line)
    team = fields.get("TeamIdentifier")
    authority = fields.get("Authority")
    # codesign prints multiple Authority lines: the first is the signing identity.
    authority = next((line.removeprefix("Authority=") for line in details.splitlines()
                      if line.startswith("Authority=")), authority)
    if not team or team == "not set" or not authority:
        raise RuntimeError(f"{path}: a team signing identity is required (ad hoc is insufficient)")
    entitlements = plistlib.loads(codesign("--display", "--entitlements", ":-", path).stdout)
    print(f"{path}: TeamIdentifier={team}; entitlements={entitlements}")
    return team, authority, entitlements


def finalize(app):
    app = Path(app).resolve(strict=True)
    contents = app / "Contents"
    source = contents / "app/resources/daemonitor-cored"
    helper = contents / "MacOS/daemonitor-cored"
    runtime = contents / "runtime"
    team, identity, host_entitlements = inspect(app)
    runtime_team, _, runtime_entitlements = inspect(runtime)
    if runtime_team != team:
        raise RuntimeError("Host and embedded runtime must have matching team identities")
    if any(entitlements.get("com.apple.security.app-sandbox") is not True
           for entitlements in (host_entitlements, runtime_entitlements)):
        raise RuntimeError("Host and runtime must each enable app-sandbox")
    if source.is_symlink() or not source.is_file() or helper.exists() or helper.is_symlink():
        raise RuntimeError("Expected exactly one resource helper and an empty nested executable destination")
    helper.parent.mkdir(exist_ok=True)
    source.replace(helper)
    helper.chmod(helper.stat().st_mode | 0o111)
    entitlements = Path(__file__).with_name("app-store-helper.entitlements")
    codesign("--force", "--sign", identity, "--options", "runtime", "--identifier",
             "io.github.cdsap.daemonitor.cored", "--entitlements", entitlements, helper)
    # Runtime/native dependencies were signed by Compose. Seal the modified outer bundle last.
    codesign("--force", "--sign", identity, "--entitlements",
             Path(__file__).with_name("app-store.entitlements"), app)
    child_team, child_identity, child_entitlements = inspect(helper)
    final_team, final_identity, _ = inspect(app)
    if (child_team != team or final_team != team or child_identity != identity
            or final_identity != identity or child_entitlements != HELPER_ENTITLEMENTS):
        raise RuntimeError("Nested helper signature, team, or inheritance entitlements do not match")
    codesign("--verify", "--deep", "--strict", app)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path)
    args = parser.parse_args()
    try:
        finalize(args.app)
    except (OSError, ValueError, RuntimeError, subprocess.CalledProcessError) as failure:
        if isinstance(failure, subprocess.CalledProcessError):
            print(failure.stderr.decode(errors="replace"), file=sys.stderr)
        parser.exit(1, f"App Store helper packaging failed: {failure}\n")
