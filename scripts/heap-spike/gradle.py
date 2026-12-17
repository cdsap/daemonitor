"""macOS experiment. Run with absolute paths to Gradle 9.6.1 and Temurin homes."""
import json
import os
from pathlib import Path
import plistlib
import pwd
import subprocess as sp
import sys
import tempfile
import time

HERE = Path(__file__).resolve().parent
MIB = 1 << 20
TASK = """
plugins { id 'java' }
tasks.register('heapProbe') {
    dependsOn 'compileJava'
    def base = project.projectDir
    doLast {
        def bean = java.lang.management.ManagementFactory.getMemoryMXBean()
        def pid = ProcessHandle.current().pid()
        def retained = []
        for (int n=0; n<40; n++) {
            if (n % 10 == 0) {
                retained.clear()
                System.gc()
            }
            retained.add(new byte[3 * 1024 * 1024])
            Thread.sleep(n < 20 ? 350 : 30)
            def used = bean.heapMemoryUsage.used
            def tmp = new File(base, "tmp")
            tmp.text = "$pid $used"
            assert tmp.renameTo(new File(base, "tick$n"))
            def ack = new File(base, "ack$n")
            for(int spin=0; !ack.exists() && spin<1000; spin++) Thread.sleep(10)
            assert ack.exists()
        }
    }
}
"""


def readers(tmp):
    bundle = tmp / "Reader.app"
    sandbox = bundle / "Contents/MacOS/reader"
    sandbox.parent.mkdir(parents=True)
    (bundle / "Contents/Info.plist").write_bytes(plistlib.dumps(dict(
        CFBundleExecutable="reader", CFBundlePackageType="APPL",
        CFBundleIdentifier="io.github.cdsap.heapspike", CFBundleVersion="1")))
    control = tmp / "control"
    for dest in (control, sandbox):
        sp.run(["clang", HERE / "read.c", "-o", dest], check=True)
    sp.run(["codesign", "-fs", "-", "--entitlements",
            HERE.parents[1] / "packaging/macos/app-store.entitlements", bundle], check=True)
    return control, sandbox


def run(gradle, jdk, folder, control, sandbox, disabled=False):
    folder.mkdir()
    (folder / "settings.gradle").write_text("rootProject.name='heaptest'\n")
    (folder / "build.gradle").write_text(TASK)
    java = folder / "src/main/java/Fixture.java"
    java.parent.mkdir(parents=True)
    java.write_text("public class Fixture {}")
    flags = "-Xmx512m -XX:+UseG1GC" + (" -XX:+PerfDisableSharedMem" if disabled else "")
    env = dict(os.environ, JAVA_HOME=str(jdk), GRADLE_USER_HOME=str(folder / "home"))
    host = Path(env["TMPDIR"]) / ("hsperfdata_" + pwd.getpwuid(os.getuid()).pw_name)
    cmd = [gradle, "--offline", "--no-daemon", "--max-workers=2", "-q",
           "-Dorg.gradle.jvmargs=" + flags, "heapProbe"]
    with sp.Popen(cmd, cwd=folder, env=env) as proc:
        for n in range(40):
            tick = folder / f"tick{n}"
            deadline = time.monotonic() + 120
            while not tick.exists():
                if proc.poll() is not None or time.monotonic() > deadline:
                    raise RuntimeError(f"Gradle failed before tick {n}")
                time.sleep(.005)
            pid, ref = map(int, tick.read_text().split())
            target = host / str(pid)
            exists = target.exists()
            used = None
            denied = None
            if exists:
                result = sp.run([control, target], capture_output=True, timeout=5)
                if result.returncode == 0:
                    used = int(result.stdout)
                if n in (0, 20):
                    denied = sp.run([sandbox, target], capture_output=True, timeout=5).returncode == 1
            (folder / f"ack{n}").touch()
            print(json.dumps(dict(jdk=jdk.name, disabled=disabled, tick=n, exists=exists,
                                  ref=ref, used=used, denied=denied,
                                  accurate=abs(used-ref) <= max(2*MIB, .05*ref) if used is not None else None)), flush=True)
        if proc.wait(timeout=60):
            raise RuntimeError("Gradle fixture failed")


if __name__ == "__main__":
    gradle, *homes = map(Path, sys.argv[1:])
    if not homes:
        sys.exit("Provide a Gradle executable and at least one JDK home")
    with tempfile.TemporaryDirectory() as temp:
        tmp = Path(temp)
        binaries = readers(tmp)
        for index, home in enumerate(homes):
            run(gradle.resolve(), home.resolve(), tmp / str(index), *binaries)
        run(gradle.resolve(), homes[0].resolve(), tmp / "disabled", *binaries, disabled=True)
