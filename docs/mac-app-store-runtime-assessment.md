# Mac App Store runtime and public API assessment

Issue: [#881](https://github.com/cdsap/daemonitor/issues/881), part of #880, Phase 1 / P0.
Source snapshot: `0d02815b7323bba100ee3f91d51b7571ac0e0c4d`.
Assessment date: 2026-12-12. Status: **PARTIAL — source audit only; runtime eligibility unproven**.

## Recommendation and acceptance evidence

Keep DIRECT distribution primary. Do not submit the current APP_STORE prototype as ready.
Compose Desktop is not ruled out by this audit, but packaging support does not establish that
the shipped JVM, Skiko, SQLite, or collector satisfy App Sandbox or App Review requirements.
The desktop UI uses the same JVM and native stack for every monitored language; replacing a
JVM-language collector with a native-language collector does not remove this UI runtime gate.

| Acceptance criterion | Evidence in this assessment | Remaining gate |
| --- | --- | --- |
| Sandboxed APP_STORE launch on a clean Mac without a system JDK; Compose, Skiko, SQLite exercised | NOT RUN. This development host is Darwin arm64, macOS 27.2.1 (26B131), with Homebrew JDK 21 available. No signed prototype was produced or launched. | A separate clean Mac/VM, a signed artifact, and the recorded exercise below. |
| Bundled JVM, native loading, Darwin APIs, each entitlement audited | Source/configuration inventory below; removal candidates identified. | Exact resolved dependency versions, packaged Mach-O imports/signatures, loaded paths, and entitlement removal results. |
| Evidence, questions for Apple, recommendation | Recorded here, with public primary references. | Apple responses and eventual review decision. Local checks cannot supply either. |

The focused documentation test was attempted with JDK 21 and an isolated Gradle user home:

```sh
./gradlew test --tests io.github.cdsap.daemonitor.docs.MacAppStoreDistributionDocTest --no-daemon
```

It stopped before configuration/tests: the wrapper could not resolve `services.gradle.org`
while fetching Gradle 9.6.1 (`UnknownHostException`). No test pass is claimed. The full suite
was not run. No runtime behavior or signing configuration is changed by this assessment.

## Policy boundary

[Apple's guidelines](https://developer.apple.com/app-store/review/guidelines/#software-requirements)
were checked for this assessment. Section 2.4.5 requires sandboxing, a self-contained bundle,
Apple submission/packaging technologies, consent for persistent background execution, no root
escalation, and Apple-managed updates. Sections 2.5.1–2.5.2 require public APIs and restrict code
that changes functionality after review. Bundling a fixed JVM is a candidate approach, not an
exception to these rules. Native symbol availability alone does not prove public API eligibility.

The [Compose packaging documentation](https://kotlinlang.org/docs/multiplatform/compose-native-distribution.html)
describes jpackage/jlink runtime images and `appStore`, `entitlementsFile`, and
`runtimeEntitlementsFile`. These are build capabilities, not an Apple approval statement. The
current documentation may differ from Compose 1.7.3; inspect that exact plugin and JDK output.

## Runtime and loading inventory

| Component | Repository evidence | Eligibility question / required proof |
| --- | --- | --- |
| UI and JVM image | Root `build.gradle.kts`: Compose 1.7.3, Kotlin 2.4.20, toolchain 21, `compose.desktop.currentOs`, `appStore = true` for APP_STORE. Explicit modules: `java.sql`, `java.net.http`, `jdk.httpserver`, `jdk.attach`, `java.management`, `jdk.management.agent`. | Toolchain major does not pin the packaging JDK vendor/build. Record both build JDK and bundled runtime `release` metadata/modules. Confirm runtime contains all required AWT, font, security and JDBC modules and launches offline without external Java. Audit libjvm, AWT/JNI libraries and jspawnhelper, not just the outer launcher. Attach/management modules are candidates for exclusion only after APP_STORE collector policy is decided. |
| Compose / Skiko / Skia | `compose.desktop.currentOs` brings platform native rendering code; there is no explicit Skiko library-path or native-signing setup in the root build. | Record exact resolved Skiko version and architecture. Inspect its loader and the packaged native paths; demonstrate no executable library extraction to writable caches is needed. Exercise rendering, text, menus, resizing and relaunch. A screenshot from an unsandboxed UI test is insufficient. |
| Kotlin SQLite | `core/build.gradle.kts` uses SQLDelight `sqlite-driver:2.0.2`; `WatcherDatabase.kt` opens `JdbcSqliteDriver`. `CoreContainer.kt` opens the database even with a supplied process source. | Resolve the transitive sqlite-jdbc version and inspect its loader. Test JNI loading, schema creation, writes, close/reopen and persistence in the app container. Go SQLite does not eliminate this path. |
| OSHI / JNA | Core exposes `oshi-core:6.6.5`; `collect/ProcessCollector.kt` provides the in-process fallback. | Resolve JNA versions and audit jnidispatch loading, native imports and sandbox-denied operations. APP_STORE currently does not exclude this fallback. |
| Go helper and SQLite | Root build builds `daemonitor-cored` with `CGO_ENABLED=0`, stages it under app resources. `cored/go.mod` pins purego 0.8.4, gopsutil/v4 4.25.8 and modernc.org/sqlite 1.59.0. | Pure-Go SQLite avoids a SQLite JNI library in this process only. `CGO_ENABLED=0` does not mean no native APIs: purego dynamically opens libSystem. Audit/sign the helper and confirm its sandbox, architecture, database and socket paths. |
| Helper launch and fallback | `core-ipc/.../GoCoreBootstrap.kt`: prefer Go, locate bundled helper then sibling/PATH binaries, `ProcessBuilder` launch, fallback to JVM if unavailable; started helper is left running for later clients. | Restrict an eventual store variant to bundled signed code and prove there is no connection to an existing unsandboxed collector. Establish consent/lifetime behavior under 2.4.5(iii). A successful fallback must not be counted as a successful sandboxed Go collector test. |
| Data and IPC paths | `platform/AppDirectories.kt` derives database, settings and Unix socket from `user.home/Library/Application Support/Daemonitor`; Gradle home is `user.home/.gradle`. | Record actual JVM and Go path resolution under App Sandbox. Verify all ordinary writes stay in the container; user grants are a separate flow. Hard-coded home conventions do not prove container redirection. |

Upstream [Skiko Library.kt](https://github.com/JetBrains/skiko/blob/master/skiko/src/jvmMain/kotlin/org/jetbrains/skiko/Library.kt)
and [SQLiteJDBCLoader](https://github.com/xerial/sqlite-jdbc/blob/master/src/main/java/org/sqlite/SQLiteJDBCLoader.java)
are loader investigation starting points, not evidence for the unresolved packaged versions.
SQLite documents `org.sqlite.lib.path`; validate any bundle-path configuration against the resolved
driver. Also inspect JNA extraction behavior. Do not treat disabling library validation as a fix
for unreviewed code, invalid signatures, sandbox denials, or nonpublic APIs.

## Darwin API audit

| Path | Finding | Disposition |
| --- | --- | --- |
| `cored/internal/platform/darwin_rusage.go` | purego opens `/usr/lib/libSystem.B.dylib`, resolves `proc_pid_rusage`, uses `rusage_info_v4`. | Match symbol/structure against the supported macOS SDK, inspect linkage, and test self vs other-process access. Exported function availability does not guarantee sandbox access. |
| `cored/internal/platform/darwin_host.go` | Resolves `sysctlbyname`, `notify_register_check`, `notify_get_state`, `notify_cancel`. Uses `kern.memorystatus_vm_pressure_level` and `com.apple.system.thermalpressurelevel`. | Public C functions do not establish that these particular keys/notification names are supported public contracts. Treat the names as unresolved/high review risk; obtain authoritative API guidance or replace/remove these probes for APP_STORE. Consider documented ProcessInfo thermal-state APIs. |
| `cored/internal/platform/collector_darwin.go`, gopsutil and OSHI fallback | Process metrics and classification depend on native process enumeration and command-line access; JVM fallback also uses Attach/JMX. | Audit exact transitive Darwin calls (including sysctl/proc queries) from resolved artifacts. Test same-UID argv, cwd, CPU/RSS and denial reporting separately. No current entitlement establishes unrestricted other-process introspection. |

This is a source-level API inventory, not a completed binary public-API scan. JVM/Skiko/JNA and
transitive gopsutil imports remain unverified until the actual artifact is available. Missing or
denied metrics must remain unavailable, not silently become measured zeroes or proof of eligibility.

## Entitlement audit

Both checked-in plists are prototype inputs. Runtime entitlements apply during runtime-image
signing; they do not automatically establish the correct policy for every nested executable.
Audit actual signed output for the app launcher, runtime executables, libraries and Go helper.

| Key | Current placement | Assessment / removal experiment |
| --- | --- | --- |
| `com.apple.security.app-sandbox` | App + runtime | Retain for store executables; verify effective sandbox at launch. |
| `com.apple.security.cs.allow-jit` | App + runtime | Candidate required for HotSpot JIT using MAP_JIT. Keep in baseline; test the exact runtime before claiming necessity. A separate interpreted-only experiment can isolate JIT from other loading failures. |
| `com.apple.security.cs.allow-unsigned-executable-memory` | App + runtime | First removal candidate: broader executable-memory permission than allow-jit. Repository configuration provides no evidence that this exact JVM/Skiko build needs it. Remove in a test copy of both policies, re-sign and exercise JIT/rendering/SQLite; do not claim removal is proven yet. |
| `com.apple.security.cs.disable-library-validation` | App + runtime | Removal candidate once all non-system native code is signed with the appropriate consistent identity and loaded from the bundle. Retention needs a specific failing library/path and documented reason; native libraries alone are not sufficient justification. |
| `com.apple.security.network.server` | App only | Keep only if the selected store surface includes the loopback MCP listener. Verify listener address and authentication. Unix socket IPC and TCP MCP are separate tests. |
| `com.apple.security.files.user-selected.read-only` | App only | Keep for a real user-selected read-only log/history flow; entitlement alone does not implement a picker or transfer access to a helper. |
| `com.apple.security.files.bookmarks.app-scope` | App only | Keep only with implemented persisted security-scoped access. Current distribution documentation says the native bookmark flow is not wired. Test relaunch and helper access explicitly. |
| `com.apple.application-identifier`, `com.apple.developer.team-identifier` | Commented placeholders only | Not active entitlements. Release signing must supply correct public identifiers/provisioning; do not use placeholder values. |
| `com.apple.security.inherit` | Absent | Evaluate for the bundled Go child and any executable helpers. Apple documents a child policy with app-sandbox + inherit; do not reuse the JVM exception plist as a helper policy. Prove the final signing output. |

Apple documents [allow-jit](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.security.cs.allow-jit),
[unsigned executable memory](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.security.cs.allow-unsigned-executable-memory),
and [library validation](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.security.cs.disable-library-validation)
as distinct hardened-runtime permissions. They do not grant sandbox file/process access.
See [embedding a helper](https://developer.apple.com/documentation/xcode/embedding-a-helper-tool-in-a-sandboxed-app)
and [sandbox inheritance](https://developer.apple.com/library/archive/documentation/Miscellaneous/Reference/EntitlementKeyReference/Chapters/EnablingAppSandbox.html):
dynamic user grants require special care across processes. No temporary exception, debugger,
root privilege, DYLD injection or executable-page-protection exception is proposed here.

No active exception has been demonstrated removable by this run; unsigned executable memory and
library-validation bypass have specific removal hypotheses above. Keep experimental entitlement
changes separate from production policies until signed runtime results establish the minimum.

## Clean-Mac experiment and evidence record

This procedure is pending, not an execution transcript. Use a disposable clean Mac/VM with a GUI
session and no separately installed JDK, Homebrew collector, or existing Daemonitor service/data.
Do not uninstall Java or change security settings on a development host to simulate this gate.

1. On an authorized packaging runner, build `./gradlew createDistributable -Pdaemonitor.distribution=APP_STORE`
   and `./gradlew packagePkg -Pdaemonitor.distribution=APP_STORE` with the required signing setup.
   Store signing assets outside the repository. Record commit, dependency report, OS/architecture,
   build JDK vendor/build, bundled runtime metadata/modules, package SHA-256 and signing mode.
   Inspect jpackage output and Apple submission validation; a `.pkg` suffix is not approval.
2. Inventory every Mach-O executable/dylib in the final app, including natives inside JARs and all
   helpers. Record `file`, `otool -L`, `nm -u`, `codesign -d --entitlements :-` per executable and
   `codesign --verify --deep --strict --verbose=2` for the final bundle. Review nested identities,
   sandbox/inherit keys, hardened-runtime flags, native import eligibility and provisioning match.
   Signature verification alone is not an effective-sandbox or public-API test.
3. Transfer that exact artifact offline to the clean host. Record absence of an installed JDK
   (inspect `/Library/Java/JavaVirtualMachines`, `/usr/libexec/java_home -V`, and known package-manager
   paths; `/usr/bin/java` may only be a stub). Launch the installed `.app` through Finder/LaunchServices
   with JAVA_HOME unset and no developer PATH. Confirm the loaded libjvm belongs to the app.
4. Verify the running UI **and** helper sandbox in Activity Monitor and record their executable
   paths. Ensure neither uses a pre-existing unsandboxed service. Exercise Compose text, scrolling,
   resize, menus/tray and repeated close/reopen. Record rendering backend and loaded Skiko library
   path/signature; cover each supported architecture on matching hardware or declare it untested.
5. In the container, create a disposable history/database, perform reads/writes and close/reopen.
   Record SQLite integrity and persistence, JNI library paths and temporary executable files.
   Distinguish Kotlin SQLDelight/JDBC from Go modernc SQLite; both need exercised paths.
6. Record same-UID process rows/argv/cwd/CPU/RSS and representative monitored-language fixtures,
   plus empty/denied results, helper startup, IPC, file grant/relaunch and quit behavior. Use synthetic
   workloads; retain only sanitized evidence. Do not capture real command lines or broad system logs.
7. Repeat steps 2–6 for separately signed variants: baseline; remove unsigned executable memory;
   remove library-validation bypass after bundling/signing native libraries; combine successful
   removals; optionally disable JIT. Change one factor at a time. Record crashes and narrowly scoped
   sandbox denials as failures, including native load paths and exact component versions.

For each run retain: artifact hash, signed entitlement inventory, clean-host/JDK evidence, launch
method, sandbox status of each process, exercised UI/SQLite operations, loaded native paths,
denials/crashes, quit/relaunch result, pass/fail per component, and untested cases. A normal Gradle
test or Developer ID/ad-hoc sandbox experiment is local evidence only. TestFlight/App Store signing
and Apple validation are additional gates; even a successful TestFlight run is not App Review approval.

## Questions for Apple and decision gates

- Is the exact bundled HotSpot/JIT and Compose/Skiko stack acceptable under 2.4.5/2.5 with the
  minimized signed policy, without downloaded code or an external runtime? Supply exact versions
  and artifact evidence; do not ask for blanket approval of all JVM apps.
- Are the pressure sysctl key, thermal notification name and specific proc queries supported public
  APIs for this purpose? If not, which documented alternatives can a sandboxed monitoring app use?
- What useful same-UID process information is supported in this sandbox, across monitored languages?
  If argv/cwd or Attach are unavailable, can the proposed reduced product surface be reviewed honestly?
- Does the bundled collector's sandbox inheritance, user-grant handling and explicit background
  consent/lifetime satisfy 2.4.5(i)–(iii)? Is the final jpackage/Xcode-tools submission acceptable?
- If a removal fails, is the narrowly evidenced JVM exception acceptable for this exact artifact?

No Apple inquiry or submission was made. Advance to a runtime feasibility decision only after the
clean-Mac matrix and binary audit succeed. Resolve unsupported APIs and collector functionality
before a store submission recommendation. Keep #881 incomplete until its hardware criterion is
actually evidenced; approval remains Apple's separate decision.
