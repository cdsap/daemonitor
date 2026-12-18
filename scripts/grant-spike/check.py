"""Test one read-only grant across reader relaunches and new JVM files."""
import os
from pathlib import Path
import plistlib
import pwd
import subprocess as sp
import sys
import tempfile
import uuid

here = Path(__file__).resolve().parent


def check(tmp, homes):
    bundle = tmp / "Reader.app"
    reader = bundle / "Contents/MacOS/reader"
    reader.parent.mkdir(parents=True)
    (bundle / "Contents/Info.plist").write_bytes(plistlib.dumps(dict(
        CFBundleExecutable="reader", CFBundlePackageType="APPL",
        CFBundleIdentifier="io.github.cdsap.heapgrant", CFBundleVersion="1")))
    sp.run(["clang", "-fobjc-arc", "-framework", "AppKit", here / "Grant.m", "-o", reader], check=True)
    sp.run(["codesign", "-fs", "-", "--identifier", "io.github.cdsap.heapgrant",
            "--entitlements", here.parents[1] / "packaging/macos/app-store.entitlements",
            bundle], check=True)
    folder = (Path(os.environ["TMPDIR"]) / ("hsperfdata_" + pwd.getpwuid(os.getuid()).pw_name)).resolve()
    token = str(uuid.uuid4())
    args = None
    try:
        for i, home in enumerate(homes):
            sp.run([home / "bin/javac", "-d", tmp, here / "Sample.java"], check=True)
            with sp.Popen([home / "bin/java", "-XX:+UseG1GC", "-Xmx128m", "-cp", tmp, "Sample"],
                          stdin=sp.PIPE, stdout=sp.PIPE, text=True) as child:
                for tick in range(3):
                    expected = int(child.stdout.readline().split()[0])
                    info = (folder / str(child.pid)).stat()
                    args = [folder, str(child.pid), str(info.st_dev), str(info.st_ino), token]
                    mode = "choose" if i == tick == 0 else "restore"
                    output = sp.check_output([reader, mode, *args], text=True,
                                             timeout=240 if mode == "choose" else 15)
                    used = int(output.splitlines()[0].split("=")[1])
                    print(home.name, mode, used, expected, flush=True)
                    if i == len(homes)-1 and tick == 2:
                        sp.run([reader, "forget", *args], check=True, timeout=15)
                        if sp.run([reader, "restore", *args], timeout=15).returncode != 6:
                            raise RuntimeError("Bookmark still readable")
                        print("Restore failed as expected after deletion")
                    child.stdin.write("\n")
                    child.stdin.flush()
    finally:
        if args:
            sp.run([reader, "forget", *args], check=True, timeout=15)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit("Supply JDK homes")
    with tempfile.TemporaryDirectory() as directory:
        check(Path(directory), list(map(Path, sys.argv[1:])))
