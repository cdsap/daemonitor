package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.domain.displayLabel
import io.github.cdsap.daemonitor.domain.model.BuildSystem
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessResourceAggregator
import io.github.cdsap.daemonitor.domain.model.ProcessRuntime
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Toolchain
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class BuildSystemSectionModelTest {

    private fun proc(
        pid: Long,
        type: ProcessType,
        buildSystem: BuildSystem,
        runtime: ProcessRuntime,
        toolchain: Toolchain = Toolchain.UNKNOWN,
        rssMb: Long = 100,
        parentPid: Long = 1,
        ownerPid: Long? = null,
        ownerStartTimeMs: Long? = null,
        subtreeRssMb: Long? = null,
        startTimeMs: Long = 1000,
    ) = GradleProcess(
        pid = pid,
        parentPid = parentPid,
        type = type,
        buildSystem = buildSystem,
        runtime = runtime,
        toolchain = toolchain,
        commandLine = type.name,
        workingDirectory = "/repo",
        projectPath = "/repo",
        cpuPercent = 10.0,
        rssMemoryMb = rssMb,
        maxHeapMb = if (runtime == ProcessRuntime.JVM) 1024 else null,
        minHeapMb = null,
        gc = if (runtime == ProcessRuntime.JVM) "G1" else null,
        startTimeMs = startTimeMs,
        status = "R",
        ownerPid = ownerPid,
        ownerStartTimeMs = ownerStartTimeMs,
        subtreeRssMemoryMb = subtreeRssMb,
    )

    @Test
    fun ordersSectionsDeterministicallyAndOmitsEmptySections() {
        val processes = listOf(
            proc(5, ProcessType.KOTLIN_DAEMON, BuildSystem.UNKNOWN, ProcessRuntime.JVM, Toolchain.KOTLIN, rssMb = 200),
            proc(4, ProcessType.KOTLIN_TOOLCHAIN, BuildSystem.AMPER, ProcessRuntime.JVM, Toolchain.KOTLIN, rssMb = 300),
            proc(3, ProcessType.XCODE_COMPILER, BuildSystem.XCODE, ProcessRuntime.NATIVE, Toolchain.SWIFT, rssMb = 250),
            proc(2, ProcessType.BAZEL_SERVER, BuildSystem.BAZEL, ProcessRuntime.JVM, Toolchain.UNKNOWN, rssMb = 500),
            proc(1, ProcessType.GRADLE_DAEMON, BuildSystem.GRADLE, ProcessRuntime.JVM, Toolchain.UNKNOWN, rssMb = 800),
        )

        val sections = buildProcessSections(processes, groupedView = false)
        assertEquals(
            listOf(BuildSystem.GRADLE, BuildSystem.BAZEL, BuildSystem.XCODE, BuildSystem.AMPER, BuildSystem.UNKNOWN),
            sections.map { it.buildSystem },
        )
        assertEquals("Kotlin Toolchain", sections[3].title)
        assertEquals("Other / Unknown", sections[4].title)
    }

    @Test
    fun selectsRuntimeAwareColumnPolicyPerSection() {
        val processes = listOf(
            proc(1, ProcessType.GRADLE_DAEMON, BuildSystem.GRADLE, ProcessRuntime.JVM, rssMb = 800),
            proc(2, ProcessType.BAZEL_SERVER, BuildSystem.BAZEL, ProcessRuntime.JVM, rssMb = 500),
            proc(3, ProcessType.BAZEL_WORKER, BuildSystem.BAZEL, ProcessRuntime.JVM, Toolchain.KOTLIN, rssMb = 400),
            proc(4, ProcessType.BAZEL_WORKER, BuildSystem.BAZEL, ProcessRuntime.NATIVE, Toolchain.SWIFT, rssMb = 300),
            proc(5, ProcessType.XCODE_BUILD_SERVICE, BuildSystem.XCODE, ProcessRuntime.NATIVE, rssMb = 420),
            proc(6, ProcessType.KOTLIN_TOOLCHAIN, BuildSystem.AMPER, ProcessRuntime.JVM, Toolchain.KOTLIN, rssMb = 350),
        )

        val sections = buildProcessSections(processes, groupedView = false, isWide = true)
            .associateBy { it.buildSystem }

        assertEquals(SectionColumnPolicy.JVM_WIDE, sections.getValue(BuildSystem.GRADLE).columnPolicy)
        assertEquals(SectionColumnPolicy.MIXED, sections.getValue(BuildSystem.BAZEL).columnPolicy)
        assertEquals(SectionColumnPolicy.NATIVE, sections.getValue(BuildSystem.XCODE).columnPolicy)
        assertEquals(SectionColumnPolicy.JVM_WIDE, sections.getValue(BuildSystem.AMPER).columnPolicy)
        assertEquals("Bazel Kotlin worker", processes[2].displayLabel())
        assertEquals("Bazel Swift worker", processes[3].displayLabel())
    }

    @Test
    fun sectionTotalsAreConsistentAcrossFlatGroupedAndCollapsedWithoutDoubleCountingBazelSubtree() {
        val processes = listOf(
            proc(
                pid = 100, type = ProcessType.BAZEL_SERVER, buildSystem = BuildSystem.BAZEL,
                runtime = ProcessRuntime.JVM, rssMb = 500, subtreeRssMb = 1400, startTimeMs = 1000,
            ),
            proc(
                pid = 101, type = ProcessType.BAZEL_WORKER, buildSystem = BuildSystem.BAZEL,
                runtime = ProcessRuntime.JVM, toolchain = Toolchain.KOTLIN, rssMb = 400,
                parentPid = 100, ownerPid = 100, ownerStartTimeMs = 1000, startTimeMs = 1100,
            ),
            proc(
                pid = 102, type = ProcessType.BAZEL_WORKER, buildSystem = BuildSystem.BAZEL,
                runtime = ProcessRuntime.NATIVE, toolchain = Toolchain.SWIFT, rssMb = 300,
                parentPid = 100, ownerPid = 100, ownerStartTimeMs = 1000, startTimeMs = 1200,
            ),
        )

        val flat = buildProcessSections(processes, groupedView = false).single()
        val grouped = buildProcessSections(processes, groupedView = true).single()
        val collapsed = buildProcessSections(processes, groupedView = true, collapsedSections = setOf(BuildSystem.BAZEL)).single()

        assertEquals(3, flat.summary.processCount)
        assertEquals(1400L, flat.summary.totalRssMb)
        assertEquals(flat.summary, grouped.summary)
        assertEquals(flat.summary, collapsed.summary)
        assertEquals(ProcessResourceAggregator.aggregate(processes), flat.summary)
        assertTrue(collapsed.collapsed)
        assertTrue(grouped.rows.first().isGroupRoot)
        assertEquals(2, grouped.rows.count { it.depth == 1 })
    }
}
