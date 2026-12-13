package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.domain.model.BuildSystem
import io.github.cdsap.daemonitor.domain.model.ProcessRuntime
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Toolchain
import kotlin.test.Test
import kotlin.test.assertEquals

class GoCoreSnapshotParserClassificationTest {

    @Test
    fun retainsNativeBazelActionRows() {
        val parsed = GoCoreSnapshotParser.parseProcesses(
            """{"sampled_at_ms": 1000, "processes": [
                {"pid": 42, "parent_pid": 41, "owner_pid": 10, "owner_start_time_ms": 100,
                 "type": "BAZEL_ACTION", "command_line": "g++ -c hello.cc",
                 "rss_memory_mb": 32, "resident_bytes": 33554432, "start_time_ms": 200, "status": "R"}
            ]}""",
        )
        assertEquals(1, parsed.size)
        assertEquals(ProcessType.BAZEL_ACTION, parsed.single().type)
        assertEquals(BuildSystem.BAZEL, parsed.single().buildSystem)
        assertEquals(ProcessRuntime.NATIVE, parsed.single().runtime)
        assertEquals(32L, parsed.single().rssMemoryMb)
        assertEquals(10L, parsed.single().ownerPid)
        assertEquals(100L, parsed.single().ownerStartTimeMs)
    }

    @Test
    fun parsesExplicitBuildSystemRuntimeAndToolchain() {
        val json = """
            {
              "sampled_at_ms": 1000,
              "processes": [
                {
                  "pid": 201,
                  "parent_pid": 200,
                  "type": "BAZEL_WORKER",
                  "build_system": "BAZEL",
                  "runtime": "JVM",
                  "toolchain": "KOTLIN",
                  "command_line": "java rules_kotlin --persistent_worker",
                  "rss_memory_mb": 420,
                  "start_time_ms": 500,
                  "status": "R"
                },
                {
                  "pid": 202,
                  "parent_pid": 200,
                  "type": "BAZEL_WORKER",
                  "build_system": "BAZEL",
                  "runtime": "NATIVE",
                  "toolchain": "SWIFT",
                  "command_line": "swift_worker --persistent_worker",
                  "rss_memory_mb": 210,
                  "start_time_ms": 501,
                  "status": "R"
                },
                {
                  "pid": 301,
                  "parent_pid": 1,
                  "type": "KOTLIN_TOOLCHAIN",
                  "build_system": "AMPER",
                  "runtime": "JVM",
                  "toolchain": "KOTLIN",
                  "command_line": "java org.jetbrains.amper.cli.MainKt build",
                  "rss_memory_mb": 310,
                  "start_time_ms": 502,
                  "status": "R"
                }
              ]
            }
        """.trimIndent()

        val parsed = GoCoreSnapshotParser.parseProcesses(json)
        assertEquals(3, parsed.size)

        val ktWorker = parsed[0]
        assertEquals(ProcessType.BAZEL_WORKER, ktWorker.type)
        assertEquals(BuildSystem.BAZEL, ktWorker.buildSystem)
        assertEquals(ProcessRuntime.JVM, ktWorker.runtime)
        assertEquals(Toolchain.KOTLIN, ktWorker.toolchain)

        val swiftWorker = parsed[1]
        assertEquals(BuildSystem.BAZEL, swiftWorker.buildSystem)
        assertEquals(ProcessRuntime.NATIVE, swiftWorker.runtime)
        assertEquals(Toolchain.SWIFT, swiftWorker.toolchain)

        val amper = parsed[2]
        assertEquals(BuildSystem.AMPER, amper.buildSystem)
        assertEquals(ProcessRuntime.JVM, amper.runtime)
        assertEquals(Toolchain.KOTLIN, amper.toolchain)
    }

    @Test
    fun appliesConservativeFallbackForOlderSnapshotsWithoutClassificationFields() {
        val json = """
            {
              "sampled_at_ms": 1000,
              "processes": [
                { "pid": 1, "parent_pid": 0, "type": "GRADLE_DAEMON", "command_line": "java GradleDaemon", "rss_memory_mb": 500, "start_time_ms": 10, "status": "R" },
                { "pid": 2, "parent_pid": 0, "type": "KOTLIN_DAEMON", "command_line": "java KotlinCompileDaemon", "rss_memory_mb": 400, "start_time_ms": 11, "status": "R" },
                { "pid": 3, "parent_pid": 0, "type": "BAZEL_WORKER", "command_line": "worker --persistent_worker", "rss_memory_mb": 300, "start_time_ms": 12, "status": "R" },
                { "pid": 4, "parent_pid": 0, "type": "XCODE_COMPILER", "command_line": "swiftc", "rss_memory_mb": 200, "start_time_ms": 13, "status": "R" },
                { "pid": 5, "parent_pid": 0, "type": "KOTLIN_TOOLCHAIN", "command_line": "java org.jetbrains.amper.cli.MainKt", "rss_memory_mb": 350, "start_time_ms": 14, "status": "R" }
              ]
            }
        """.trimIndent()

        val parsed = GoCoreSnapshotParser.parseProcesses(json)
        assertEquals(5, parsed.size)

        // Gradle daemon -> GRADLE / JVM / UNKNOWN
        assertEquals(BuildSystem.GRADLE, parsed[0].buildSystem)
        assertEquals(ProcessRuntime.JVM, parsed[0].runtime)
        assertEquals(Toolchain.UNKNOWN, parsed[0].toolchain)

        // Unattributed Kotlin daemon -> UNKNOWN build system (NOT Gradle!) / JVM / KOTLIN
        assertEquals(BuildSystem.UNKNOWN, parsed[1].buildSystem)
        assertEquals(ProcessRuntime.JVM, parsed[1].runtime)
        assertEquals(Toolchain.KOTLIN, parsed[1].toolchain)

        // Legacy Bazel worker -> BAZEL / UNKNOWN runtime (NOT JVM!) / UNKNOWN
        assertEquals(BuildSystem.BAZEL, parsed[2].buildSystem)
        assertEquals(ProcessRuntime.UNKNOWN, parsed[2].runtime)
        assertEquals(Toolchain.UNKNOWN, parsed[2].toolchain)

        // Xcode compiler -> XCODE / NATIVE / UNKNOWN
        assertEquals(BuildSystem.XCODE, parsed[3].buildSystem)
        assertEquals(ProcessRuntime.NATIVE, parsed[3].runtime)
        assertEquals(Toolchain.UNKNOWN, parsed[3].toolchain)

        // Kotlin Toolchain -> AMPER / JVM / KOTLIN
        assertEquals(BuildSystem.AMPER, parsed[4].buildSystem)
        assertEquals(ProcessRuntime.JVM, parsed[4].runtime)
        assertEquals(Toolchain.KOTLIN, parsed[4].toolchain)
    }
}
