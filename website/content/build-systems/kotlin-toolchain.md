# Kotlin Toolchain / Amper

Daemonitor recognizes standalone **Kotlin Toolchain / Amper** CLI processes separately from Gradle's Kotlin compiler daemon.

## Process identification

| Process type | Display label | Signature |
|---|---|---|
| `KOTLIN_TOOLCHAIN` | Kotlin Toolchain | `org.jetbrains.amper.cli.MainKt` |
| `KOTLIN_DAEMON` | Kotlin daemon | `org.jetbrains.kotlin.daemon` or `KotlinCompileDaemon`. Build system is Gradle, Bazel, Amper, or Unknown from ancestry and command-line markers |

Both `daemonitor-cored` (`cored/internal/poll/poll.go`) and Kotlin `core/` (`GradleProcessClassifier.kt`) apply this classification consistently.

## Telemetry and presentation

- **Runtime**: Treated as a JVM process (`IsJVMProcessType("KOTLIN_TOOLCHAIN") == true`).
- **JVM arguments**: Parses `-Xmx`, `-Xms`, and `-XX:+Use*GC`.
- **Live JVM metrics**: Eligible for full JVM probing in `daemonitor-cored` (`jcmd`, `jstat`, `jinfo` — heap, metaspace, GC, JIT, code cache, class loading, safepoints) and Attach/JMX live heap in the Kotlin fallback collector.
- **Desktop and TUI**: Appears in the live process table with JVM columns and full Process Inspector / Details support.
- **CLI**: Included in `daemonitor-cli ps`. `--ecosystem amper` and `--ecosystem kotlin-toolchain` select `KOTLIN_TOOLCHAIN`. `--ecosystem gradle` selects processes whose build system is Gradle, including a Gradle-attributed `KOTLIN_DAEMON`, and does not select the Amper CLI.

## Project attribution and known limitations

- **Project path**: `KOTLIN_TOOLCHAIN` sets `ProjectPath` from the process working directory in both `daemonitor-cored` and the Kotlin collector. A live `KOTLIN_DAEMON` keeps `ProjectPath` null because the daemon is shared across projects. `WorkingDirectory` remains the OS cwd for both.
- **Ephemeral lifetime**: `KOTLIN_TOOLCHAIN` is a CLI process rather than a persistent daemon and does not act as a hierarchy root in Grouped view.
- **Compile windows**: A `KOTLIN_DAEMON` whose command line sets `-Dkotlin.daemon.log.path` records one history row per compilation, from `Starting compilation with args` to `Done with result`. Result `0` is success. A daemon that does not name a log file is not matched by scanning the temp directory. Amper CLI output is not a build row; `daemonitor-cli observe -- ./amper build` remains the session summary for that invocation.
- **Gradle session total**: A Gradle observation includes a `KOTLIN_DAEMON` when one of its compile windows overlaps the session and the compilation text contains the session project path. Other Kotlin daemons stay out of that total. The process project path does not confirm the daemon. Bazel and Xcode session totals are unchanged.
- **Scope**: Recognition specifically targets `org.jetbrains.amper.cli.MainKt`. Arbitrary standalone `kotlinc` or Kotlin/Native compiler processes outside Gradle/Amper are not classified as `KOTLIN_TOOLCHAIN`.
