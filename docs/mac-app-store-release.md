# Mac App Store packaging and TestFlight validation

This runbook covers #887, helper signing in #882 and storage in #883. This runbook does not establish App Store readiness. The source assessments
in [distribution](mac-app-store-distribution.md),
[runtime](mac-app-store-runtime-assessment.md), and
[storage](mac-app-store-storage.md) remain release gates.

## Protected configuration

An administrator must create **both** GitHub environments before enabling the
workflow: `mac-app-store-validation` and `mac-app-store-upload`. Require independent
reviewers, prevent self-review and administrator bypass, and restrict deployment
branches to protected `main`. Protect `.github/workflows/`, `build.gradle.kts`,
`scripts/mac-app-store-*` and this runbook through required code review. A workflow
file cannot configure or prove these server-side controls. Without them, do not run.
Use ephemeral GitHub-hosted macOS runners; never a shared signing host.

Configure the following environment-scoped values; do not put them in repository
secrets, Gradle properties, logs, support bundles or uploaded artifacts:

| Name | Kind | Purpose |
| --- | --- | --- |
| `STORE_TEAM_ID` | Variable | Apple ten-character team ID |
| `STORE_IDENTITY` | Secret | Common name suffix shared by Mac App Distribution and Mac Installer Distribution certificates, as expected by Compose 1.7.3 |
| `STORE_CERTIFICATES_BASE64` | Secret | PKCS#12 containing both distribution identities and private keys |
| `STORE_CERTIFICATES_PASSWORD` | Secret | PKCS#12 password |
| `STORE_APP_PROFILE_BASE64` | Secret | Mac App Store profile for `io.github.cdsap.daemonitor` |
| `STORE_RUNTIME_PROFILE_BASE64` | Secret | Mac App Store profile for `com.oracle.java.io.github.cdsap.daemonitor` |
| `STORE_API_KEY_ID`, `STORE_API_ISSUER` | Secrets | App Store Connect API key identifiers |
| `STORE_API_PRIVATE_KEY_BASE64` | Secret | Base64 `.p8` API key with minimum upload role and app access |

Apple does not provide an upload prohibition through this workflow's validate
flag: API credentials can upload. Both environments therefore require approval;
restrict key access in App Store Connect and separately control the upload
reviewer group. Rotate/revoke keys and certificates when access changes. Do not
enable Actions step/runner debug logging for signing runs.

The bundle ID is fixed to match runtime container paths. Register the app and JVM
runtime IDs, enable App Sandbox, and issue matching distribution profiles. The
script checks team, exact ID, platform, expiry and absence of device/development
provisioning. Profiles and generated entitlements stay in runner temporary storage.
The current JVM exception set is retained, not declared minimal; entitlement
minimization experiments and native library loading remain runtime review gates.

Marketing version comes from `nativePackageVersion` in source. Supply an unused,
increasing `build_number` from 1 through 9999 for `CFBundleVersion`, including
retries after successful upload. Check existing App Store Connect builds first.
Do not reuse a version/build pair for a different binary.

## Before the first validation

Confirm that the operator dispatching the workflow has a different account from
the approving reviewer. Check repository branch protection separately from the
environment's main-only deployment rule. Configure validation credentials first.
Leave the upload environment empty until an upload is authorized.

Run these tests from the repository root without release credentials.

```sh
python3 -B packaging/macos/test_app_store_helper.py
python3 -B scripts/test_mac_app_store.py
```

On macOS the helper suite uses real ad hoc signatures on a temporary executable.
The pipeline test simulates Apple tools and carries generated profile entitlements
through helper relocation, host resealing and verification of an expanded package.
A signed validation run is still required. Both signing calls must use the isolated
keychain. The host must retain the exact prepared rights including the team and
app IDs. The only cored executable must be in `Contents/MacOS` with exactly
the sandbox and inheritance keys.

## Run and authorize

1. Review the exact protected-main commit, prerequisite evidence, supported OS and
   architecture coverage, version/build pair and outstanding concerns below.
2. Dispatch **Mac App Store validation and release** on `main`, with
   `authorize_upload=false`. Approve the validation environment for that commit.
3. The runner builds `packagePkg -Pdaemonitor.distribution=APP_STORE`, verifies the
   installer certificate/trust, expands the actual installer, checks bundle/build
   versions, both embedded profiles, exact app/runtime entitlements, nested Mach-O
   signatures and executable sandbox flags, then runs `xcrun altool --validate-app`.
   Missing signatures, cored, profiles, entitlements or a failed Apple result stop
   the job. No `notarytool`/Developer ID flow substitutes for Store validation.
4. To submit a TestFlight candidate, dispatch with `authorize_upload=true` and
   obtain the **upload environment** approval. This rebuilds and revalidates before
   `altool --upload-app`; record the resulting package SHA-256 and commit. Validation
   from a previous run does not authorize a different binary. The first upload is
   needed to perform the TestFlight checks; it is not production release approval.
5. Record App Store Connect processing results, warnings and build ID privately.
   An accepted upload does not mean processing succeeded or testing is available.
   Resolve errors or a "Not Available for Testing" state before distributing.

Only a generic pass, package hash and upload acceptance are printed. Raw tool
output is withheld and deleted, including failure diagnostics. On failure, use an
authorized private ephemeral runner to investigate; never publish raw profiles,
logs or key material. Cleanup runs on failure/cancellation where the runner is
alive; ephemeral runner destruction is the final boundary for forced termination.
No installer or app artifacts or signing caches are exported to GitHub. Retain
sanitized validation evidence in the release record below.

## Reviewer instructions and synthetic sample data

Install the specified build through TestFlight into a fresh macOS user account.
No Daemonitor account or login is required. Record the TestFlight build ID and
bundle version; a locally installed `.pkg` is not TestFlight proof. Use only local
synthetic projects named `review-gradle`, `review-bazel` and `review-xcode`.
Do not use employer projects, private paths, credentials or personal repositories.

Prepare workloads before disconnecting the network:

- Gradle: create `settings.gradle` with `rootProject.name = 'review-gradle'` and
  `build.gradle` with `tasks.register('reviewWork') { doLast { Thread.sleep(30000) } }`.
  Run a preinstalled supported Gradle with `--daemon --offline reviewWork` so the
  daemon and build stay observable. Select its Gradle home through the app's
  folder grant flow, never by changing entitlements or disabling sandboxing.
- Bazel: create an empty `MODULE.bazel`, and `BUILD.bazel` containing
  `genrule(name = "review", outs = ["review.txt"], cmd = "sleep 30; echo synthetic > $@")`.
  Run `bazel build //:review` once online to prepare tools, then clean the output
  and rebuild offline with the same installed toolchain.
- Xcode: create the standard empty macOS app named `review-xcode`, without a team,
  cloud capabilities or dependencies. Run a local Debug build with code signing
  disabled. Repeat clean/build while monitoring. Retain this synthetic project
  with the release's private reviewer attachments so reviewers use identical input.

Expected sample output is the text `synthetic` in Bazel's `review.txt`, a completed
Gradle `reviewWork` task and a successful empty Xcode app build. These are workload
fixtures, not imported monitoring records. Live Monitor should show available
build processes, tool identity, CPU and RSS; record denied/missing argv, cwd and
heap explicitly. A successful build alone is not a successful monitoring test.

Reviewer navigation: launch Daemonitor, open Live Monitor, run each workload,
inspect process rows and history, exercise folder access in Settings, then Quit
from the application menu. Compare the same workload in DIRECT. Do not mark a
blank process list as success merely because the app launches. If folder access
recovery is unavailable or helper startup fails, record FAIL and keep release blocked.

## Clean-Mac TestFlight matrix

Run **every scenario for Gradle, Bazel and Xcode**, on the minimum supported macOS
version and latest supported macOS version, on both Intel and Apple Silicon where
claimed supported. Record exact OS, hardware, tool/JDK/Xcode versions and any
unsupported combinations. `macos-15` packaging CI is not this hardware matrix.

| Scenario | Required observation | Result |
| --- | --- | --- |
| Fresh install and launch | No prior profiles, caches, grants or DIRECT state needed; UI and cored IPC work | NOT RUN |
| Live workload | Same-UID process classification, CPU/RSS, argv/cwd availability and history verified per tool | NOT RUN |
| Offline launch/relaunch | App launches, stored history opens and local workload monitoring works without update requests | NOT RUN |
| Permission denial/recovery | Cancel grant; show useful blocked state; grant folder; read logs; revoke/move folder; regrant; persist after relaunch | NOT RUN |
| Upgrade previous TestFlight build | History/settings/bookmarks preserved; one current helper; no stale socket failure | NOT RUN |
| DIRECT coexistence | Independent container, database and IPC; no migration or cross-writing | NOT RUN |
| Quit and relaunch | Windows/menu close; no orphan helper/server/socket; clean next launch | NOT RUN |
| Privacy and network | No unexpected outbound connections; no update download; redact exported paths/argv | NOT RUN |

For each row retain a sanitized screenshot or trace, expected/actual outcome,
timestamp, tester and build ID. A skipped/unsupported combination needs a reason;
never convert it to PASS. Record sandbox denials and crashes privately.

## Privacy disclosures and review concerns

Draft App Store privacy answers must be checked against the final binary and
network observation. Daemonitor observes local build process metadata, command
lines, project paths, resource usage and Gradle logs; command lines/logs can contain
sensitive values. Explain folder consent, local container retention/deletion and
user-initiated exports in reviewer notes and the public privacy policy. Test that
exports and diagnostics do not unintentionally expose this data. Do not select
"Data Not Collected" until all bundled code, network use and external services
have been audited. Confirm the public support/privacy URLs and final disclosure
answers in App Store Connect before App Review.

Open concerns: same-UID process visibility under App Sandbox; supported public
process/thermal APIs; JVM entitlement minimums; JNI extraction/loading (including
SQLite); inherited helper sandbox behavior and shutdown; folder bookmark recovery;
external CLI/plugin compatibility; and reviewer-visible usefulness if argv/cwd or
heap is denied. See the runtime assessment for the component audit. No temporary
exception or additional entitlement is automatically granted by this workflow.

## Validation record and DIRECT regression report

Current status: **BLOCKED for production release**. No Apple account configuration,
signing, upload, App Store processing or clean-Mac TestFlight run was performed in
this worktree. Protected environment setup is also unverified.

Local validation on 2026-12-13: ten Python verifier/release-gate regression tests PASS;
`bash -n scripts/mac-app-store-release.sh` PASS. Focused Gradle invocation
`./gradlew :test --tests '*MacAppStore*Test' --no-daemon --no-configuration-cache`
was BLOCKED before compilation: isolated wrapper download could not resolve
`services.gradle.org`. No full-suite or Kotlin compilation pass is claimed.
Workflow YAML parsing with Ruby's YAML parser also passed. Signing and Apple
commands in release-gate tests use synthetic stubs; these are guard/cleanup tests,
not evidence of a signed installer or Apple service acceptance.

DIRECT source regression review: default channel, bundle ID, DMG packaging,
version, updater, storage and IPC code are unchanged. All new signing/profile/build
configuration is inside the APP_STORE branch. Runtime DIRECT regression is
**NOT RUN**, not a source-review PASS. Before production approval, record:

| DIRECT check against same commit | Result/evidence |
| --- | --- |
| Existing focused distribution/updater/path tests and host `./gradlew test` | Pending host verification |
| `packageDmg -Pdaemonitor.distribution=DIRECT` and packaged launch | NOT RUN |
| Gradle/Bazel/Xcode monitoring with same synthetic workloads | NOT RUN |
| GitHub update behavior, storage continuity, Quit/relaunch | NOT RUN |

Release owner fills in: commit; package SHA-256; marketing/build version; signing
team/profile expiry (no raw profiles); workflow URL/environment approval; Xcode/JDK
and architecture; Apple validation and processing result; TestFlight build ID;
each matrix result with sanitized evidence; privacy/support URLs and approved
disclosures; DIRECT report; unresolved concerns with owner and disposition; and
explicit final release decision. TestFlight upload approval and App Review
submission/production authorization are separate decisions.

References: [Compose 1.7.3 signing and TestFlight configuration](https://github.com/JetBrains/compose-multiplatform/blob/v1.7.3/tutorials/Signing_and_notarization_on_macOS/README.md),
[Apple upload/validation tooling](https://developer.apple.com/help/app-store-connect/manage-builds/upload-builds/),
[Apple Store profiles](https://developer.apple.com/help/account/provisioning-profiles/create-an-app-store-provisioning-profile/).
