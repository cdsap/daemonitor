# Process types reference

This page lists every process type identifier emitted by `daemonitor-cored` (`cored/internal/poll/poll.go`, `xcode.go`) and Kotlin `core/` (`ProcessType` in `GradleProcess.kt`).

## Classification table (in precedence order)

| Type identifier | Display label | Ecosystem | Runtime | Matching signature | Hierarchy root | Live JVM probe |
|---|---|---|---|---|---|---|
| `GRADLE_DAEMON` | Gradle daemon | Gradle | JVM | `org.gradle.launcher.daemon.bootstrap.GradleDaemon` or `GradleDaemon` | Yes | Yes |
| `BAZEL_SERVER` | Bazel server | Bazel | JVM | `A-server.jar` + (`--product_name=Bazel` or `--output_base=`) | Yes (owner) | Yes (embedded JDK) |
| `BAZEL_WORKER` | Bazel worker (`Java`/`Kotlin`/`Swift worker`) | Bazel | JVM / Native / Unknown | `--persistent_worker` + `JavaBuilder_deploy.jar`, `rules_kotlin`, `rules_swift`, `io.bazel.`, `_bazel_`, `rules_java` | No | If `JVM` |
| `BAZEL_TEST` | Bazel test | Bazel | JVM / Native / Unknown | `BazelTestRunner`, `-Dbazel.test_suite=`, `test-setup.sh`, or promoted native test leaf (`.runfiles` + sandbox) | No | If `JVM` |
| `BAZEL_ACTION` | Bazel action | Bazel | Native | Known compiler or linker under a Bazel server, or a native executable under a Bazel sandbox, excluding wrappers | No | No |
| `KOTLIN_DAEMON` | Kotlin daemon | Gradle / Bazel / Amper / Unknown | JVM | `org.jetbrains.kotlin.daemon` or `KotlinCompileDaemon` | No | Yes |
| `KOTLIN_TOOLCHAIN` | Kotlin Toolchain | Kotlin Toolchain / Amper | JVM | `org.jetbrains.amper.cli.MainKt` | No | Yes |
| `TEST_WORKER` | Gradle test worker | Gradle | JVM | `GradleWorkerMain` + `Gradle Test Executor` | No | Yes |
| `GRADLE_WORKER` | Gradle worker | Gradle | JVM | `GradleWorkerMain` + `Gradle Worker Daemon` | No | Yes |
| `UNKNOWN_GRADLE_WORKER` | Unknown Gradle worker | Gradle | JVM | `GradleWorkerMain` (other) | No | Yes |
| `GRADLE_WRAPPER` | Gradle wrapper | Gradle | JVM | `GradleWrapperMain`, `gradle-wrapper.jar`, `org.gradle.appname=gradlew`, or `gradlew` | No | No |
| `JAVA_GRADLE_RELATED` | Java (Gradle) | Gradle (fallback) | JVM | `java` binary + `-Dorg.gradle.*` or `org.gradle.(launcher\|process\|tooling\|internal\|api\|workers).` | No | Yes |
| `XCODE_BUILD` | Xcode build | Xcode | Native | `xcodebuild` | No | No |
| `XCODE_BUILD_SERVICE` | Xcode build service | Xcode | Native | `SWBBuildService`, `XCBBuildService` | Yes | No |
| `XCODE_COMPILER` | Xcode compiler | Xcode | Native | Scoped `swift-frontend`, `swiftc`, `clang`, `clang++` (or unscoped under Xcode anchor in `cored`) | No | No |
| `XCODE_TOOL` | Xcode build tool | Xcode | Native | Scoped `ld`, `ld-prime`, `actool`, `ibtool`, `ibtoold`, `dsymutil`, `momc`, `mapc`, `metal`, `metallib`, `appintentsmetadataprocessor`, `clang-stat-cache`, `swift-driver`, `tapi`; plus ancestor-verified `codesign`, `lipo`, `strip`, `bitcode_strip`, `plutil`, `sh`, `bash`, `zsh` in `cored` | No | No |

## Unrecognized processes

Processes that do not match any rule above are ignored and are not stored in `watcher.db` or returned by `/v1/processes`. `Xcode.app` (the IDE GUI) is explicitly excluded.

## Session ecosystems

Observation sessions (`POST /v1/sessions` and `daemonitor-cli observe`) take their ecosystem from the command: `gradle` or `gradlew`, `xcodebuild`, `swift`, or `swiftc`, `amper`, `bazel` or `bazelisk`, and `generic` for any other binary. A `kotlin` binary is `generic`.
