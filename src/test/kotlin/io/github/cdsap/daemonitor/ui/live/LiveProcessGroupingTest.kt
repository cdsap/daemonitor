package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import kotlin.test.Test
import kotlin.test.assertEquals

class LiveProcessGroupingTest {

    private fun process(
        pid: Long,
        parentPid: Long,
        type: ProcessType = ProcessType.GRADLE_DAEMON,
        rss: Long = 100,
        cpu: Double? = 10.0,
    ) = GradleProcess(
        pid = pid,
        parentPid = parentPid,
        type = type,
        commandLine = "java $type",
        workingDirectory = "/project",
        projectPath = "/project",
        cpuPercent = cpu,
        rssMemoryMb = rss,
        maxHeapMb = null,
        minHeapMb = null,
        gc = null,
        startTimeMs = pid,
        status = "RUNNING",
    )

    @Test
    fun `grouped rows aggregate daemon resources and retain child targets`() {
        val daemon = process(pid = 100, parentPid = 1, rss = 1_000, cpu = 12.0)
        val worker = process(pid = 200, parentPid = daemon.pid, type = ProcessType.GRADLE_WORKER, rss = 250, cpu = 7.5)
        val executor = process(pid = 300, parentPid = worker.pid, type = ProcessType.TEST_WORKER, rss = 125, cpu = null)
        val unrelated = process(pid = 400, parentPid = 1, type = ProcessType.KOTLIN_DAEMON, rss = 50)

        val rows = groupedLiveProcessRows(listOf(daemon, worker, executor, unrelated))

        assertEquals(listOf(100L, 200L, 300L, 400L), rows.map { it.targetPid })
        assertEquals(listOf(0, 1, 2, 0), rows.map { it.depth })
        assertEquals(true, rows.first().isGroupRoot)
        assertEquals(2, rows.first().groupChildCount)
        assertEquals(1_375L, rows.first().process.rssMemoryMb)
        assertEquals(19.5, rows.first().process.cpuPercent)
        assertEquals(daemon.pid, rows.first().targetPid)
        assertEquals(worker.pid, rows[1].targetPid)
        assertEquals(executor.pid, rows[2].targetPid)
    }

    @Test
    fun `grouped rows treat bazel server as hierarchy root`() {
        val bazel = process(pid = 500, parentPid = 1, type = ProcessType.BAZEL_SERVER, rss = 800, cpu = 5.0)
        val child = process(pid = 501, parentPid = bazel.pid, type = ProcessType.JAVA_GRADLE_RELATED, rss = 200, cpu = 1.0)

        val rows = groupedLiveProcessRows(listOf(bazel, child))

        assertEquals(2, rows.size)
        assertEquals(true, rows.first().isGroupRoot)
        assertEquals(ProcessType.BAZEL_SERVER, rows.first().process.type)
        assertEquals(1_000L, rows.first().process.rssMemoryMb)
        assertEquals(bazel.pid, rows.first().targetPid)
        assertEquals(child.pid, rows[1].targetPid)
    }

    @Test
    fun `grouped rows leave leaves unchanged and keep missing cpu unavailable`() {
        val leaf = process(pid = 10, parentPid = 1, type = ProcessType.GRADLE_WORKER, rss = 42, cpu = null)

        val rows = groupedLiveProcessRows(listOf(leaf))

        assertEquals(1, rows.size)
        assertEquals(leaf, rows.single().process)
        assertEquals(null, rows.single().process.cpuPercent)
        assertEquals(false, rows.single().isGroupRoot)
    }

    @Test
    fun `bazel owner bridges wrappers and uses inclusive totals once`() {
        val root = process(100, 1, ProcessType.BAZEL_SERVER).copy(
            subtreeRssMemoryMb = 500, subtreeCpuPercent = 25.0,
        )
        val worker = process(102, 101, ProcessType.BAZEL_WORKER).copy(
            ownerPid = 100, ownerStartTimeMs = root.startTimeMs,
        )
        val rows = groupedLiveProcessRows(listOf(root, worker))
        assertEquals(1, rows.first().groupChildCount)
        assertEquals(1, rows[1].depth)
        assertEquals(500L, rows.first().process.rssMemoryMb)
        assertEquals(25.0, rows.first().process.cpuPercent)
        val reused = groupedLiveProcessRows(listOf(root.copy(startTimeMs = 101), worker))
        assertEquals(0, reused.first().groupChildCount)
        assertEquals(0, reused[1].depth)
        val directReused = groupedLiveProcessRows(listOf(root.copy(startTimeMs = 101), worker.copy(parentPid = root.pid)))
        assertEquals(0, directReused.first().groupChildCount)
        val hiddenOnly = groupedLiveProcessRows(listOf(root)).single()
        assertEquals(false, hiddenOnly.isGroupRoot)
        assertEquals(500L, hiddenOnly.process.rssMemoryMb)
    }

    @Test
    fun `xcode roots sum measured footprints and retain process counters`() {
        for (type in listOf(ProcessType.XCODE_BUILD_SERVICE, ProcessType.XCODE_BUILD)) {
            val root = process(700, 1, type, rss = 100, cpu = 2.0).copy(
                physicalFootprintBytes = 1_000,
                peakResidentBytes = 2_000,
                diskReadBytes = 3_000,
                diskWriteBytes = 4_000,
            )
            val child = process(701, root.pid, ProcessType.XCODE_COMPILER, rss = 20, cpu = 3.0).copy(
                physicalFootprintBytes = 500,
                peakResidentBytes = 6_000,
                diskReadBytes = 7_000,
                diskWriteBytes = 8_000,
            )
            val grandchild = process(702, child.pid, ProcessType.XCODE_COMPILER, rss = 10, cpu = null)
            val measuredGrandchild = process(703, child.pid, ProcessType.XCODE_COMPILER, rss = 5, cpu = 1.0)
                .copy(physicalFootprintBytes = 250)
            val unrelated = process(710, 1, ProcessType.XCODE_COMPILER).copy(physicalFootprintBytes = 9_000)

            val rows = groupedLiveProcessRows(listOf(root, child, grandchild, measuredGrandchild, unrelated))

            assertEquals(listOf(700L, 701L, 702L, 703L, 710L), rows.map { it.targetPid })
            assertEquals(listOf(0, 1, 2, 2, 0), rows.map { it.depth })
            assertEquals(3, rows.first().groupChildCount)
            assertEquals(
                root.copy(rssMemoryMb = 135, cpuPercent = 6.0, physicalFootprintBytes = 1_750),
                rows.first().process,
            )
            assertEquals(listOf(child, grandchild, measuredGrandchild, unrelated), rows.drop(1).map { it.process })
        }
    }

    @Test
    fun `xcode footprint sums preserve unavailable and measured zero values`() {
        for (type in listOf(ProcessType.XCODE_BUILD_SERVICE, ProcessType.XCODE_BUILD)) {
            val root = process(700, 1, type)
            val child = process(701, root.pid, ProcessType.XCODE_COMPILER)
            for (footprint in listOf(null, 0L, 500L)) {
                val measuredChild = child.copy(physicalFootprintBytes = footprint)
                val rows = groupedLiveProcessRows(listOf(root, measuredChild))
                assertEquals(footprint, rows.first().process.physicalFootprintBytes)
                assertEquals(measuredChild, rows[1].process)
            }
            val measuredRoot = root.copy(physicalFootprintBytes = 1_000)
            val rows = groupedLiveProcessRows(listOf(measuredRoot, child))
            assertEquals(1_000L, rows.first().process.physicalFootprintBytes)
            assertEquals(child, rows[1].process)
            assertEquals(measuredRoot, groupedLiveProcessRows(listOf(measuredRoot)).single().process)
        }
    }

    @Test
    fun `non xcode roots keep their own footprint`() {
        for (type in listOf(ProcessType.GRADLE_DAEMON, ProcessType.BAZEL_SERVER)) {
            val root = process(700, 1, type).copy(physicalFootprintBytes = 1_000)
            val child = process(701, root.pid, ProcessType.JAVA_GRADLE_RELATED).copy(physicalFootprintBytes = 500)
            val rows = groupedLiveProcessRows(listOf(root, child))
            assertEquals(1_000L, rows.first().process.physicalFootprintBytes)
            assertEquals(child, rows[1].process)
        }
    }

    @Test
    fun `xcodebuild roots preserve targets without adopting shared or orphan processes`() {
        val a = process(700, 1, ProcessType.XCODE_BUILD)
        val b = process(710, 1, ProcessType.XCODE_BUILD)
        val child = process(701, a.pid, ProcessType.XCODE_COMPILER, rss = 20)
        val shared = process(720, 1, ProcessType.XCODE_BUILD_SERVICE)
        val orphan = process(721, 1, ProcessType.XCODE_COMPILER)
        val rows = groupedLiveProcessRows(listOf(a, b, child, shared, orphan))
        assertEquals(listOf(700L, 701L, 710L, 720L, 721L), rows.map { it.targetPid })
        assertEquals(1, rows.first().groupChildCount)
        assertEquals(120L, rows.first().process.rssMemoryMb)
        assertEquals(child, rows[1].process)
        assertEquals(a.startTimeMs, rows.first().process.startTimeMs)
        val reparented = groupedLiveProcessRows(listOf(a, b, child.copy(parentPid = 1), shared, orphan))
        assertEquals(true, reparented.none { it.isGroupRoot || it.depth > 0 })
        val unknown = groupedLiveProcessRows(listOf(a, child.copy(startTimeMs = 0)))
        assertEquals(true, unknown.none { it.isGroupRoot || it.depth > 0 })
        val reused = groupedLiveProcessRows(listOf(a.copy(startTimeMs = 702), child))
        assertEquals(true, reused.none { it.isGroupRoot || it.depth > 0 })
    }

    @Test
    fun `xcode group root sums measured footprint and keeps disk and peak on the service`() {
        val service = process(800, 1, ProcessType.XCODE_BUILD_SERVICE, rss = 120).copy(
            physicalFootprintBytes = 100,
            peakResidentBytes = 900,
            diskReadBytes = 50,
            diskWriteBytes = 60,
        )
        val compiler = process(801, service.pid, ProcessType.XCODE_COMPILER, rss = 280).copy(
            physicalFootprintBytes = 250,
            peakResidentBytes = 300,
            diskReadBytes = 1_000,
        )
        val tool = process(802, service.pid, ProcessType.XCODE_TOOL, rss = 40).copy(
            diskReadBytes = 7,
        )

        val rows = groupedLiveProcessRows(listOf(service, compiler, tool))

        assertEquals(350L, rows.first().process.physicalFootprintBytes)
        assertEquals(250L, rows[1].process.physicalFootprintBytes)
        assertEquals(null, rows[2].process.physicalFootprintBytes)
        assertEquals(900L, rows.first().process.peakResidentBytes)
        assertEquals(50L, rows.first().process.diskReadBytes)
        assertEquals(60L, rows.first().process.diskWriteBytes)
        assertEquals(1_000L, rows[1].process.diskReadBytes)

        val unmeasured = groupedLiveProcessRows(
            listOf(
                process(810, 1, ProcessType.XCODE_BUILD),
                process(811, 810, ProcessType.XCODE_COMPILER),
            ),
        )
        assertEquals(null, unmeasured.first().process.physicalFootprintBytes)

        val childOnly = groupedLiveProcessRows(
            listOf(
                process(820, 1, ProcessType.XCODE_BUILD),
                process(821, 820, ProcessType.XCODE_COMPILER).copy(physicalFootprintBytes = 400),
            ),
        )
        assertEquals(400L, childOnly.first().process.physicalFootprintBytes)
        assertEquals(400L, childOnly[1].process.physicalFootprintBytes)
    }
}
