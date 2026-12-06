#!/usr/bin/env python3
"""Materialize the recorded macOS benchmark commands for local checkout paths."""
import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('product_root', type=Path)
    parser.add_argument('workload_root', type=Path)
    parser.add_argument('fixture_root', type=Path)
    parser.add_argument('jdk_root', type=Path)
    parser.add_argument('results_root', type=Path)
    args = parser.parse_args()
    if platform.system() != 'Darwin' or platform.machine() != 'arm64':
        parser.error('The recorded native Xcode/clang fixture requires macOS ARM64; other native platforms remain coverage gaps')
    product, workload, fixture, jdk, results = [getattr(args, key).resolve() for key in ['product_root', 'workload_root', 'fixture_root', 'jdk_root', 'results_root']]
    for root, revision in [(product, 'bbb4d1dd4ab4ca135df8d07f58ad371e7c1435e2'), (workload, '2292e269ed3db42b39f3e55163db0ff9e05bad27')]:
        actual = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=root, text=True).strip()
        if actual != revision:
            parser.error(f'{root} must be checked out at {revision}')
    if Path(os.environ.get('JAVA_HOME', '')).resolve() != jdk:
        parser.error('Export JAVA_HOME to the supplied JDK 21 before generating or running the commands')
    bazel = shutil.which('bazel')
    if not bazel or subprocess.check_output([bazel, '--version'], text=True).strip() != 'bazel 9.3.3':
        parser.error('The recorded fixture requires Bazel 9.3.3')
    app = product / 'build/compose/binaries/main/app/Daemonitor.app/Contents/MacOS/Daemonitor'
    core = product / 'build/native-cli-dist/bin/daemonitor-cored'
    cli = core.with_name('daemonitor-cli')
    if not all((path.is_file() for path in [app, core, cli, jdk / 'bin/java', fixture / 'driver.py'])):
        parser.error('Build the product distributions and extract the fixture before generating configurations')
    results.mkdir(parents=True, exist_ok=False)
    configs = results / 'configs'
    configs.mkdir()
    local = json.loads((fixture / 'workloads.json').read_text())
    old_fixture = '/private/tmp/daemonitor-141-workloads'
    old_workload = '/private/tmp/daemonitor-141-parity'
    for entry in local['workloads'].values():
        entry['cwd'] = entry['cwd'].replace(old_fixture, str(fixture)).replace(old_workload, str(workload))
        entry['command'] = [arg.replace(old_fixture, str(fixture)).replace(old_workload, str(workload)).replace('/opt/homebrew/bin/bazel', bazel) for arg in entry['command']]
    local_path = results / 'workloads.local.json'
    local_path.write_text(json.dumps(local, indent=2) + '\n')
    worker = Path(__file__).resolve().with_name('worker-forks.init.gradle')
    driver = [sys.executable, str(fixture / 'driver.py'), str(local_path)]
    hardware = platform.platform() + '; ' + subprocess.check_output(['sysctl', '-n', 'hw.model', 'hw.memsize', 'hw.logicalcpu'], text=True).strip().replace('\n', '; ')
    base = dict(core=str(core), cli=str(cli), cwd=str(workload), jdk=str(jdk / 'bin/java'), hardware=hardware, evidence_kind='native-host', warmups=1, repetitions=7, sample_seconds=1, settle_seconds=2, timeout_seconds=600, core_args=[], desktop=['/usr/bin/env', 'JAVA_TOOL_OPTIONS=-Duser.home=' + str(results / 'desktop-profile'), str(app), '--core-socket', '{socket}', '--db', '{db}'])

    def save(name, config):
        (configs / (name + '.json')).write_text(json.dumps(config, indent=2) + '\n')
    save('soak', dict(base, command=[*driver, 'mix', '--seconds', '28800'], warmup_command=[*driver, 'mix'], modes=['desktop'], repetitions=1, timeout_seconds=30600, workload='One eight-hour real Gradle/Kotlin, Bazel, Xcode and 16-job build mix; pinned archived fixture; warm compiler daemon'))
    for name in ['idle', 'gradle', 'bazel', 'xcode', 'high-process', 'sustained-workers']:
        command = [sys.executable, '-c', 'import time; time.sleep(10)'] if name == 'idle' else [*driver, name]
        if name == 'sustained-workers':
            command = [str(workload / 'gradlew'), '--offline', '--no-daemon', '--rerun-tasks', '--max-workers=16', '-Pkotlin.compiler.execution.strategy=daemon', '-I', str(worker), ':core:test']
        config = dict(base, command=command, timeout_seconds=1200 if name == 'sustained-workers' else 600, workload=f'{name}; source/cache/worker policy as recorded in the fixture README and 1.4.1 performance receipt')
        save('matrix-' + name, config)
        save('noise-' + name, dict(config, modes=['off'], repetitions=4))
        save('heldout-' + name, dict(config, repetitions=3))
    print(f'Wrote configurations to {configs}. No workloads were started. Run the committed collector-benchmark.py with one configuration and a NEW output directory.')
if __name__ == '__main__':
    main()
