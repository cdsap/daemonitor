# Mac App Store Distribution

TestFlight build 4 evidence: [Phase 1 monitoring comparison](store-phase1-monitoring.md).

Issue: cdsap/daemonitor#108

Signed packaging and TestFlight procedure: [Store release workflow (#887)](mac-app-store-release.md).
Protected environment configuration, Apple validation, clean-Mac results and DIRECT
regression evidence must be recorded there before release approval.

Phase 1 follow-up: [Compose Desktop runtime and public API eligibility (#881)](mac-app-store-runtime-assessment.md),
part of #880. That assessment records the current source audit, entitlement removal experiments,
and the outstanding clean-Mac runtime gate for **all monitored languages**. Neither this document
nor the `MacAppStoreSandboxAssessment` inventory establishes App Review approval.

## Recommendation

Do **not** ship Daemonitor on the Mac App Store until a signed, sandboxed App Store build proves
that same-UID Gradle/JVM process introspection still returns usable command lines, working
directories, CPU, and RSS under App Sandbox. That capability is load-bearing for Live Monitor and
has **no public App Store entitlement**.

Keep **direct distribution** (signed/notarized DMG + GitHub Releases updater) as the primary macOS
channel. Introduce an `APP_STORE` packaging/runtime variant so sandbox packaging, entitlement
minimums, updater gating, and `~/.gradle` access design can be validated without changing the
default `DIRECT` release path.

## Distribution channels

| Channel | Package | Updates | Sandbox |
|---------|---------|---------|---------|
| `DIRECT` (default) | GitHub Releases `.dmg` / `.zip` | In-app GitHub Releases updater | Not required (Developer ID + notarization) |
| `APP_STORE` | App Store `.pkg` / TestFlight | Apple only — in-app GitHub updater disabled | Required |

Select the channel at package time:

```bash
./gradlew packageDmg -Pdaemonitor.distribution=DIRECT
./gradlew packagePkg -Pdaemonitor.distribution=APP_STORE
```

The selected value is embedded in `daemonitor-build.properties` as `distribution=` and exposed to
runtime code as `DistributionChannel`.

## Sandbox validation matrix

Status meanings:

- **Compatible** — expected to work with listed entitlements.
- **Requires entitlement** — needs an explicit App Sandbox entitlement.
- **Requires user grant** — needs security-scoped bookmark / Open panel for `~/.gradle`.
- **Likely incompatible** — no public entitlement; App Review temporary exceptions are unreliable.
- **Runtime proof required** — code path exists, but only a sandboxed App Store-signed build can confirm.

| Feature | Status | Notes |
|---------|--------|-------|
| Detect running Gradle/JVM processes | Runtime proof required / Likely incompatible | OSHI enumerates same-UID processes via sysctl/`proc_*`. App Sandbox commonly blanks or denies other-process argv; without command lines, Gradle classification degrades or fails. |
| Read CPU and RSS | Runtime proof required | Often still available for same-UID processes, but must be confirmed under the App Store sandbox + JVM runtime entitlements. |
| Read live JVM heap (Attach/JMX) | Likely incompatible | Requires `jdk.attach` into other same-UID JVMs. App Sandbox commonly denies attach; Daemonitor marks heap unavailable and keeps RSS / `-Xmx`. See [jvm-heap-collection.md](jvm-heap-collection.md). |
| Read process command line / JVM arguments | Likely incompatible | `KERN_PROCARGS2` / equivalent access is typically denied in App Sandbox. No public entitlement restores it. |
| Resolve process working directories | Likely incompatible | Same restriction family as argv; cwd is best-effort today even outside the sandbox. |
| Read and monitor `~/.gradle/daemon/` | Requires user grant | Outside the container. Direct home access is blocked unless a temporary home-relative exception is approved (App Review risk) or the user grants folder access. |
| Security-scoped bookmarks for `~/.gradle` | Requires user grant | Use `com.apple.security.files.user-selected.read-only` + `com.apple.security.files.bookmarks.app-scope`, persist bookmark data under Application Support, and start access before daemon-log reads. Native bookmark APIs are not yet wired; App Store builds must treat missing grants as a blocked Gradle home. |
| Local MCP server on `127.0.0.1` | Requires entitlement | Compatible with `com.apple.security.network.server` (and client only if outbound calls remain). App Store builds must not use the GitHub updater. |
| Desktop → headless/background mode | Runtime proof required | Relaunching the same signed bundle should stay inside the sandbox. Tray/menu-bar helpers and ProcessBuilder relaunch need smoke tests on a sandboxed build. |
| GitHub Releases in-app updater | Incompatible with App Store rules | Disabled for `APP_STORE`. Updates are managed by Apple. |

## Minimum App Sandbox entitlements

The minimum has **not been demonstrated**. The following are the existing prototype entitlements,
not an approved or experimentally minimized set. See the [#881 audit](mac-app-store-runtime-assessment.md#entitlement-audit)
before treating a JVM exception as necessary. App + JVM runtime files live under `packaging/macos/`:

- `app-store.entitlements`
- `app-store-runtime.entitlements`

Current keys for Daemonitor's intended App Store surface:

| Entitlement | Why |
|-------------|-----|
| `com.apple.security.app-sandbox` | Required for App Store / TestFlight |
| `com.apple.security.cs.allow-jit` | Candidate for JVM JIT; exact packaged JVM requires validation |
| `com.apple.security.cs.allow-unsigned-executable-memory` | Removal candidate; no repository evidence that the exact runtime needs it |
| `com.apple.security.cs.disable-library-validation` | Removal candidate after all bundled native code is signed consistently and loaded from the bundle |
| `com.apple.security.network.server` | Bind MCP HTTP to `127.0.0.1` |
| `com.apple.security.files.user-selected.read-only` | User-picked `~/.gradle` (or parent) access |
| `com.apple.security.files.bookmarks.app-scope` | Persist that grant across launches |

Optional / high App Review risk:

| Entitlement | Why avoid by default |
|-------------|----------------------|
| `com.apple.security.temporary-exception.files.home-relative-path.read-only` for `.gradle/` | May restore daemon-log monitoring without a folder picker, but temporary exceptions are frequently rejected. Prefer security-scoped bookmarks. |
| Any temporary exception aimed at process argv/cwd | There is no supported App Store path for unrestricted process introspection. |

Provisioning profiles, Apple Distribution signing identity, and `embedded.provisionprofile` files are
**not** checked into the repository. Supply them only on the App Store packaging runner.

## Incompatible or high-risk behavior

1. **Core Live Monitor classification** depends on other-process command lines. If the sandbox blanks
   argv, Daemonitor cannot reliably classify Gradle daemons, wrappers, Kotlin daemons, or test
   workers — a functional loss, not a packaging polish issue.
2. **Unbounded `~/.gradle` reads** without user grant or an approved temporary exception.
3. **Self-updating from GitHub Releases** inside an App Store build (Guideline / App Store Review).
4. **Outbound update checks** on App Store builds — disable with the `APP_STORE` channel.
5. **Extracting and executing unsigned native code outside the bundle** — App Store sandbox builds
   must ship required native libraries inside the app resources layout.

## Runtime behavior for `APP_STORE`

- `DistributionChannel.APP_STORE` is read from build metadata.
- `UpdateService` returns `UpdateCheckResult.ManagedByAppStore` and never contacts GitHub Releases.
- Settings shows that updates are managed by the Mac App Store; no download/restart actions.
- Gradle daemon-home probing reports when `~/.gradle` is unreadable so a future bookmark flow can
  prompt the user instead of silently showing empty history.

## What still must be proven on hardware

Create a sandboxed App Store-signed build (local Developer ID sandbox experiment is not sufficient
for final sign-off) and verify:

1. OSHI still returns Gradle process rows with command line + RSS + CPU for same-UID JVMs.
2. Working directories remain populated often enough for project attribution.
3. After granting `~/.gradle` via Open panel + bookmark, daemon log discovery and tailing work.
4. MCP binds to `127.0.0.1` and answers authenticated requests.
5. Desktop → headless relaunch and tray actions still work.
6. Each signed executable's actual entitlements are audited and minimized using the #881 experiment matrix.

## Decision

Dual-channel architecture is the right end state, but **App Store distribution is not ready to
replace or ship beside DIRECT** until process introspection is proven under sandbox. Implement the
`DIRECT` / `APP_STORE` variant and entitlement scaffolding now; keep releasing macOS users through
GitHub Releases until the sandbox matrix above is green on a real App Store build.

## Nested Go helper packaging and launch (#882)

Apple's [helper guidance](https://developer.apple.com/documentation/xcode/embedding-a-helper-tool-in-a-sandboxed-app)
requires the child to carry exactly `com.apple.security.app-sandbox` and
`com.apple.security.inherit`. `packaging/macos/app-store-helper.entitlements` supplies those two keys;
the Go child receives no JVM exceptions or independent file access entitlements.

For `APP_STORE`, Compose first constructs its app image and signs the embedded runtime and native
dependencies. The app-image task then runs `packaging/macos/finalize-app-store-helper.py` before
`packagePkg` consumes that image. The finalizer checks the existing host and runtime signatures,
moves the resource executable into `Contents/MacOS/daemonitor-cored`, makes it executable, signs
that child using the host's signing identity, and reseals the outer app last. It checks the child,
host, and runtime separately, requires matching teams, checks the child's exact entitlement set,
and verifies the complete final signature. It never uses `codesign --deep` to sign. Unsigned or
ad hoc images fail this step. Python 3 is required on the packaging runner. Provisioning and
signing identities remain runner configuration; this task does not provision an identity.

On the authorized signing runner, configure Compose signing as usual, for example:

```bash
./gradlew packagePkg -Pdaemonitor.distribution=APP_STORE \
  -Pcompose.desktop.mac.sign=true \
  -Pcompose.desktop.mac.signing.identity='Your identity name (TEAMID)'
```

The installed host resolves the helper relative to `compose.application.resources.dir`, exclusively
at `Contents/MacOS/daemonitor-cored`. It never searches PATH or runs the resources copy for
`APP_STORE`. The desktop retains the child process handle and stops that child on window Quit,
normal application return, or JVM shutdown. Reopening starts a new child. It does not attach to
an already-running core, and only accepts health from the child it just started. Its socket uses a
short process-specific name under the JVM temporary directory to avoid replacing a shared core socket. Startup failures
are printed to stderr and exit unsuccessfully; child stderr remains visible. A later IPC failure
remains a Go-core failure rather than switching collectors. App Store launches reject
`--jvm-collector` and `--core-socket`. `DIRECT` retains its existing resources/bin/PATH lookup,
optional JVM collector, fallback, and shared long-lived core.

### Signed installed-app proof gate

**Not yet proven:** local regression tests exercise packaging order with a mocked signer and
process ownership with a real subprocess. They do not establish an inherited Apple sandbox,
App Store eligibility, or successful runtime access. No signed installed-app result is recorded
for #882. Run the following on a clean Mac with the authorized team-signed installer before
marking the issue's signed-runtime acceptance complete:

1. Install the produced `.pkg`. Inspect the installed app, `Contents/runtime`, and
   `Contents/MacOS/daemonitor-cored` independently using `codesign --verify --strict` and
   `codesign --display --verbose=4 --entitlements :-`. Save the team/identity and entitlements for
   each; the child must have exactly the two inheritance keys, and the resource copy must be absent.
   Also run `codesign --verify --deep --strict` against the installed app.
2. Launch the **installed host**, retaining stderr, with PATH cleared of Go and daemonitor tools.
   Use the normal container database. Record the helper PID and `/v1/health` response and confirm
   that collection is served by that PID. Running the helper directly from Terminal is not an
   inheritance test. If container path resolution or IPC is denied, record a failure here.
3. Quit the host. Confirm that its recorded child PID exits, then reopen and confirm a different
   healthy child PID. Repeat Quit, including the macOS Quit action. Record any surviving child as
   a failure. This is host relaunch/restart proof, not a claim of automatic crash recovery.
4. Create a new disposable directory outside the app container, with no Open-panel grant or
   bookmark. Confirm the current user can write a harmless control file there from Terminal.
   Launch the installed host with `--db /absolute/path/to/that/directory/control.db`.
   Require **helper-originated permission denial** on stderr and unsuccessful host startup, with
   no JVM fallback and no database created. A host-only failure or an unrelated signing/IPC error
   is inconclusive. Do not use protected personal files as the control. Delete the disposable
   directory after the test.
5. Relaunch normally after the denied control; confirm recovery and shutdown again. Save macOS,
   architecture, JDK, commit, installer identity, observed paths/PIDs, errors, and pass/fail results.
   Keep #881's runtime/entitlement eligibility gate separate from this helper gate.
6. Build `createDistributable -Pdaemonitor.distribution=DIRECT` and inspect/launch that app. Its
   helper must remain executable under resources, and shared-core behavior and explicit JVM
   selection must still work. This packaging regression does not require an App Store identity.

Focused local regression commands:

```bash
python3 -B -m unittest discover -s packaging/macos -p 'test_*.py'
./gradlew :core-ipc:test --tests '*AppStoreCoreTest' --tests '*GoCoreBootstrapTest' \
  :test --tests '*DesktopLaunchOptionsTest'
```
