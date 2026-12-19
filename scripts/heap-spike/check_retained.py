"""macOS: JAVA_HOME=<JDK> /usr/bin/python3 scripts/heap-spike/check_retained.py [--sandbox]"""
import os
from pathlib import Path
import plistlib
import pwd
import sys
import subprocess as sp
import tempfile

here = Path(__file__).resolve().parent
jdk = Path(os.environ["JAVA_HOME"])
folder = Path(os.environ["TMPDIR"]) / ("hsperfdata_" + pwd.getpwuid(os.getuid()).pw_name)


def run(tmp, reader_path, mode, sandbox=False):
    with sp.Popen([jdk / "bin/java", "-XX:+UseG1GC", "-Xmx128m", "-cp", tmp, "Sample"],
                  stdin=sp.PIPE, stdout=sp.PIPE) as child:
        try:
            assert child.stdout.readline()
            counter = folder / str(child.pid)
            with sp.Popen([reader_path, "choose" if sandbox else folder, str(child.pid)],
                          stdin=sp.PIPE, stdout=sp.PIPE) as reader:
                try:
                    first = int(reader.stdout.readline())
                    assert first > 0 and int(reader.stdout.readline()) == 0
                    # Only remove this disposable child's own counter file.
                    assert child.poll() is None
                    counter.unlink()
                    child.stdin.write(b"xx")
                    child.stdin.flush()
                    assert child.stdout.readline() and child.stdout.readline()
                    reader.stdin.write(b"u")
                    reader.stdin.flush()
                    second = int(reader.stdout.readline())
                    assert second > first + (16 << 20), (first, second)
                    if mode == "r":
                        counter.touch(exist_ok=False, mode=0o600)
                    if mode == "e":
                        child.stdin.close()
                        child.wait(timeout=5)
                    reader.stdin.write(mode.encode())
                    reader.stdin.flush()
                    assert reader.wait(timeout=12) == 0
                    print(mode, first, second, "passed")
                finally:
                    if reader.poll() is None:
                        reader.kill()
        finally:
            if child.poll() is None:
                child.terminate()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        tmp = Path(work)
        sp.run([jdk / "bin/javac", "-d", tmp, here.parent / "grant-spike/Sample.java"], check=True)
        sandbox = "--sandbox" in sys.argv
        bundle = tmp / "Reader.app"
        reader = bundle / "Contents/MacOS/reader"
        reader.parent.mkdir(parents=True)
        sp.run(["clang", "-fobjc-arc", "-framework", "AppKit", "-I", jdk / "include",
                "-I", jdk / "include/darwin", here / "retained.m", "-o", reader], check=True)
        if sandbox:
            identifier = "io.github.cdsap.retainedtest"
            (bundle / "Contents/Info.plist").write_bytes(plistlib.dumps(dict(
                CFBundleExecutable="reader", CFBundlePackageType="APPL",
                CFBundleIdentifier=identifier, CFBundleVersion="1")))
            sp.run(["codesign", "-fs", "-", "--identifier", identifier,
                    "--entitlements", here.parents[1] / "packaging/macos/app-store.entitlements",
                    bundle], check=True)
            run(tmp, reader, "d", sandbox=True)
        else:
            for mode in ("r", "d", "e"):
                run(tmp, reader, mode)
