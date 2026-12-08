package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.LiveJvmHeap
import io.github.cdsap.daemonitor.persistence.RetainedProcessSample
import io.github.cdsap.daemonitor.domain.model.ProcessType
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import io.github.cdsap.daemonitor.domain.displayLabel

class VisualChartModelTest {

    @Test
    fun `live timeline total counts a subtree root and its children once`() {
        val vm = LiveViewModel(clockMs = { 1_000 })
        val root = process(1, type = ProcessType.BAZEL_SERVER, rss = 100, heapLimit = null)
            .copy(startTimeMs = 100, subtreeRssMemoryMb = 150)
        val child = process(2, type = ProcessType.XCODE_COMPILER, rss = 50, heapLimit = null)
            .copy(parentPid = 1, ownerPid = 1, ownerStartTimeMs = 100)
        vm.onPoll(listOf(root, child))
        val chart = VisualChartModel.timelineChart(vm.state.value.rssTimeline, listOf(root, child))
        assertEquals(150L, chart.points.single().valuesBySeriesId[VisualChartModel.TOTAL_SERIES_ID])
        assertEquals(100L, chart.points.single().valuesBySeriesId[VisualChartModel.rssSeriesId(1)])
        assertEquals(50L, chart.points.single().valuesBySeriesId[VisualChartModel.rssSeriesId(2)])
    }

    @Test
    fun `retained native footprint is plotted in MB with unavailable gaps`() {
        val vm = VisualTimelineViewModel()
        val request = vm.selectRange(VisualTimeRange.ONE_HOUR)!!
        vm.onSamples(request, VisualTimeRange.ONE_HOUR, listOf(
            RetainedProcessSample(1_000, 1, 10, physicalFootprintBytes = 100 * 1024 * 1024),
            RetainedProcessSample(2_000, 1, 10),
            RetainedProcessSample(3_000, 1, 10, physicalFootprintBytes = 0),
            RetainedProcessSample(4_000, 1, 10, physicalFootprintBytes = 300 * 1024 * 1024),
        ))
        val native = process(1, type = ProcessType.XCODE_BUILD, rss = 10, heapLimit = null)
            .copy(physicalFootprintBytes = 999 * 1024 * 1024)
        val chart = VisualChartModel.forMode(
            VisualChartModel.timelineChart(vm.state.value.samples, listOf(native), useLiveValueFallbacks = false),
            VisualMetricMode.MEMORY,
        )
        val footprint = chart.series.single { it.metric == TimelineMetric.PHYSICAL_FOOTPRINT }
        assertTrue(footprint.defaultVisible)
        assertEquals(listOf(100L, null, 0L, 300L), chart.points.map { chart.value(it, footprint) })
        assertTrue(chart.series.any { it.metric == TimelineMetric.RSS && it.pid == 1L })
    }

    @Test
    fun `live footprint is sampled without falling back across missing ticks`() {
        var now = 1_000L
        val vm = LiveViewModel(clockMs = { now })
        val native = process(1, type = ProcessType.XCODE_BUILD, rss = 10, heapLimit = null)
        vm.onPoll(listOf(native.copy(physicalFootprintBytes = 42 * 1024 * 1024)))
        now = 2_000
        vm.onPoll(listOf(native))
        val chart = VisualChartModel.timelineChart(vm.state.value.rssTimeline, listOf(native))
        val footprint = chart.series.single { it.metric == TimelineMetric.PHYSICAL_FOOTPRINT }
        assertEquals(listOf(42L, null), chart.points.map { chart.value(it, footprint) })
    }

    @Test
    fun `live type labels and detail titles include bazel server`() {
        assertEquals("Bazel server", ProcessType.BAZEL_SERVER.displayLabel())
        assertEquals("Bazel server / Process detail", ProcessType.BAZEL_SERVER.detailPanelTitle())
        assertEquals("Gradle daemon / Process detail", ProcessType.GRADLE_DAEMON.detailPanelTitle())
        assertEquals("Process detail", ProcessType.GRADLE_WORKER.detailPanelTitle())
    }

    @Test
    fun `timeline chart includes rss used and limit series`() {
        val processes = listOf(
            process(pid = 1, type = ProcessType.GRADLE_DAEMON, rss = 60, heapLimit = 512, heapUsed = 80),
            process(pid = 2, type = ProcessType.GRADLE_WORKER, rss = 40, heapLimit = null, heapUsed = null),
        )
        val chart = VisualChartModel.timelineChart(
            samples = listOf(
                RssTimelineSample(
                    atMs = 1_000,
                    totalRssMb = 100,
                    byPid = mapOf(1L to 60L, 2L to 40L),
                    heapLimitByPid = mapOf(1L to 512L),
                    heapUsedByPid = mapOf(1L to 80L),
                ),
                RssTimelineSample(
                    atMs = 2_000,
                    totalRssMb = 150,
                    byPid = mapOf(1L to 90L, 2L to 60L),
                    heapLimitByPid = mapOf(1L to 512L),
                    heapUsedByPid = mapOf(1L to 90L),
                ),
            ),
            processes = processes,
        )

        assertEquals(
            listOf(
                VisualChartModel.TOTAL_SERIES_ID,
                VisualChartModel.TOTAL_HEAP_USED_SERIES_ID,
                VisualChartModel.TOTAL_HEAP_LIMIT_SERIES_ID,
                VisualChartModel.rssSeriesId(1),
                VisualChartModel.heapUsedSeriesId(1),
                VisualChartModel.heapLimitSeriesId(1),
                VisualChartModel.rssSeriesId(2),
            ),
            chart.series.map { it.id },
        )
        assertTrue(chart.series.first().isTotal)
        assertEquals(
            TimelineMetric.HEAP_USED,
            chart.series.first { it.id == VisualChartModel.heapUsedSeriesId(1) }.metric,
        )
        assertEquals(
            TimelineMetric.HEAP_LIMIT,
            chart.series.first { it.id == VisualChartModel.heapLimitSeriesId(1) }.metric,
        )
        assertEquals(100L, chart.points[0].valuesBySeriesId[VisualChartModel.TOTAL_SERIES_ID])
        assertEquals(80L, chart.points[0].valuesBySeriesId[VisualChartModel.TOTAL_HEAP_USED_SERIES_ID])
        assertEquals(512L, chart.points[0].valuesBySeriesId[VisualChartModel.TOTAL_HEAP_LIMIT_SERIES_ID])
        assertEquals(60L, chart.points[0].valuesBySeriesId[VisualChartModel.rssSeriesId(1)])
        assertEquals(80L, chart.points[0].valuesBySeriesId[VisualChartModel.heapUsedSeriesId(1)])
        assertEquals(512L, chart.points[0].valuesBySeriesId[VisualChartModel.heapLimitSeriesId(1)])
        assertEquals(40L, chart.points[0].valuesBySeriesId[VisualChartModel.rssSeriesId(2)])
        assertEquals(90L, chart.points[1].valuesBySeriesId[VisualChartModel.rssSeriesId(1)])
    }

    @Test
    fun `timeline chart exposes extended metrics without making them default noise`() {
        val chart = VisualChartModel.timelineChart(
            samples = listOf(
                RssTimelineSample(
                    atMs = 1_000,
                    totalRssMb = 100,
                    byPid = mapOf(1L to 100L),
                    extendedByPid = mapOf(1L to ProcessMetricSample(threadCount = 24, readBytes = 4096)),
                ),
            ),
            processes = listOf(process(pid = 1, rss = 100, heapLimit = null, heapUsed = null)),
        )

        val threads = chart.series.first { it.id == VisualChartModel.extendedSeriesId(1, TimelineMetric.THREADS) }
        assertEquals(false, threads.defaultVisible)
        assertEquals(24L, chart.points.single().valuesBySeriesId[threads.id])
        assertTrue(chart.series.any { it.metric == TimelineMetric.READ_BYTES })
    }

    @Test
    fun `forMode keeps memory totals and drops io series`() {
        val chart = VisualChartModel.timelineChart(
            samples = listOf(
                RssTimelineSample(
                    atMs = 1_000,
                    totalRssMb = 100,
                    byPid = mapOf(1L to 100L),
                    heapUsedByPid = mapOf(1L to 40L),
                    heapLimitByPid = mapOf(1L to 512L),
                    extendedByPid = mapOf(1L to ProcessMetricSample(threadCount = 24, readBytes = 4096)),
                ),
            ),
            processes = listOf(process(pid = 1, rss = 100, heapLimit = 512, heapUsed = 40)),
        )

        val memory = VisualChartModel.forMode(chart, VisualMetricMode.MEMORY)
        assertTrue(memory.series.any { it.id == VisualChartModel.TOTAL_SERIES_ID })
        assertTrue(memory.series.none { it.metric == TimelineMetric.READ_BYTES })

        val io = VisualChartModel.forMode(chart, VisualMetricMode.IO)
        assertTrue(io.series.none { it.isTotal })
        assertTrue(io.series.all { it.metric in setOf(TimelineMetric.READ_BYTES, TimelineMetric.WRITE_BYTES) })
    }

    @Test
    fun `timeline chart exposes cpu series and cpu mode without inventing zeros`() {
        val chart = VisualChartModel.timelineChart(
            samples = listOf(
                RssTimelineSample(
                    atMs = 1_000,
                    totalRssMb = 100,
                    byPid = mapOf(1L to 100L, 2L to 50L),
                    extendedByPid = mapOf(1L to ProcessMetricSample(cpuPercent = 24L)),
                ),
                RssTimelineSample(
                    atMs = 2_000,
                    totalRssMb = 110,
                    byPid = mapOf(1L to 110L, 2L to 50L),
                ),
            ),
            processes = listOf(
                process(pid = 1, rss = 100, heapLimit = null, heapUsed = null),
                process(pid = 2, rss = 50, heapLimit = null, heapUsed = null),
            ),
        )

        val cpuSeriesId = VisualChartModel.extendedSeriesId(1, TimelineMetric.CPU)
        val cpuSeries = chart.series.first { it.id == cpuSeriesId }
        assertEquals(TimelineMetric.CPU, cpuSeries.metric)
        assertEquals(24L, chart.points[0].valuesBySeriesId[cpuSeriesId])
        assertTrue(cpuSeriesId !in chart.points[1].valuesBySeriesId)
        assertTrue(chart.series.none { it.pid == 2L && it.metric == TimelineMetric.CPU })

        val cpuMode = VisualChartModel.forMode(chart, VisualMetricMode.CPU)
        assertTrue(cpuMode.series.none { it.isTotal })
        assertTrue(cpuMode.series.all { it.metric == TimelineMetric.CPU })
        assertEquals("%", VisualMetricMode.CPU.axisUnit)
    }

    @Test
    fun `timeline chart keeps only the active window`() {
        val chart = VisualChartModel.timelineChart(
            samples = listOf(
                RssTimelineSample(atMs = 0, totalRssMb = 10),
                RssTimelineSample(atMs = 20_000, totalRssMb = 20),
                RssTimelineSample(atMs = 40_000, totalRssMb = 30),
                RssTimelineSample(atMs = 55_000, totalRssMb = 40),
            ),
            processes = emptyList(),
            windowEndMs = 55_000,
            windowDurationMs = 30_000,
        )

        assertEquals(listOf(30L, 40L), chart.points.map { it.valuesBySeriesId.getValue(VisualChartModel.TOTAL_SERIES_ID) })
    }

    @Test
    fun `retained timeline does not fill missing heap values from live processes`() {
        val chart = VisualChartModel.timelineChart(
            samples = listOf(RssTimelineSample(atMs = 1_000, totalRssMb = 100, byPid = mapOf(1L to 100L))),
            processes = listOf(process(pid = 1, rss = 100, heapLimit = 512, heapUsed = 80)),
            useLiveValueFallbacks = false,
        )

        assertTrue(
            chart.series.none {
                it.pid == 1L && (it.metric == TimelineMetric.HEAP_USED || it.metric == TimelineMetric.HEAP_LIMIT)
            },
        )
    }

    @Test
    fun `live macOS disk counters produce labelled rates without logical substitution`() {
        var now = 1_000L
        val live = LiveViewModel(clockMs = { now })
        val native = process(1, type = ProcessType.XCODE_BUILD, rss = 100, heapLimit = null)
            .copy(diskReadBytes = 10_000, diskWriteBytes = 20_000)
        live.onPoll(listOf(native))
        now = 3_500
        live.onPoll(listOf(native.copy(diskReadBytes = 15_000, diskWriteBytes = 30_000)))
        val chart = VisualChartModel.forMode(
            VisualChartModel.timelineChart(live.state.value.rssTimeline, listOf(native)),
            VisualMetricMode.IO,
        )
        assertEquals("B/s", VisualMetricMode.IO.axisUnit)
        assertEquals(2, chart.series.size)
        val read = chart.series.single { it.label.endsWith("Disk read") }
        val write = chart.series.single { it.label.endsWith("Disk write") }
        assertEquals(null, chart.value(chart.points.first(), read))
        assertEquals(2_000L, chart.points.last().valuesBySeriesId[read.id])
        assertEquals(4_000L, chart.points.last().valuesBySeriesId[write.id])
    }

    @Test
    fun `io rates keep gaps resets reused pids and unknown identities unavailable`() {
        val vm = VisualTimelineViewModel()
        val request = vm.selectRange(VisualTimeRange.ONE_HOUR)!!
        fun row(at: Long, start: Long, read: Long?) =
            RetainedProcessSample(
                timestampMs = at, pid = 1, rssMemoryMb = 10,
                startTimeMs = start, diskReadBytes = read,
            )
        vm.onSamples(request, VisualTimeRange.ONE_HOUR, listOf(
            row(1_000, 100, 1_000), row(2_500, 100, 4_000),
            row(3_000, 100, null), row(4_000, 100, 5_000),
            row(5_000, 100, 10), row(6_000, 100, 10),
            row(7_000, 200, 50_000), row(9_000, 200, 56_000),
            row(10_000, 0, 60_000), row(11_000, 0, 70_000),
        ))
        val chart = VisualChartModel.forMode(
            VisualChartModel.timelineChart(vm.state.value.samples, emptyList()), VisualMetricMode.IO,
        )
        val read = chart.series.single { it.label.endsWith("Disk read") }
        assertEquals(listOf(null, 2_000L, null, null, null, 0L, null, 3_000L, null, null),
            chart.points.map { it.valuesBySeriesId[read.id] })
        assertTrue(chart.series.none { it.label.contains("Logical") })
    }

    @Test
    fun `mixed disk and logical rates retain their own semantics`() {
        val vm = VisualTimelineViewModel()
        val request = vm.selectRange(VisualTimeRange.ONE_HOUR)!!
        vm.onSamples(request, VisualTimeRange.ONE_HOUR, listOf(1_000L, 3_000L).flatMap { at ->
            listOf(
                RetainedProcessSample(
                    at, 1, 10, startTimeMs = 100,
                    diskReadBytes = at * 2, diskWriteBytes = at * 3,
                    readBytes = at * 10, writeBytes = at * 20,
                ),
                RetainedProcessSample(
                    at, 2, 10, startTimeMs = 200, readBytes = at * 5,
                ),
            )
        })
        val chart = VisualChartModel.forMode(
            VisualChartModel.timelineChart(vm.state.value.samples, emptyList()), VisualMetricMode.IO,
        )
        assertEquals(5, chart.series.size)
        fun rate(pid: Long, label: String) = chart.points.last().valuesBySeriesId[
            chart.series.single { it.pid == pid && it.label.endsWith(label) }.id]
        assertEquals(2_000L, rate(1, "Disk read"))
        assertEquals(3_000L, rate(1, "Disk write"))
        assertEquals(10_000L, rate(1, "Logical read"))
        assertEquals(20_000L, rate(1, "Logical write"))
        assertEquals(5_000L, rate(2, "Logical read"))
    }

    @Test
    fun `disappearing processes and non advancing timestamps break rate baselines`() {
        fun sample(at: Long, bytes: Long?) = RssTimelineSample(
            atMs = at, totalRssMb = 10,
            extendedByPid = if (bytes == null) emptyMap() else mapOf(
                1L to ProcessMetricSample(diskReadBytes = bytes, startTimeMs = 100),
            ),
        )
        val chart = VisualChartModel.forMode(VisualChartModel.timelineChart(
            listOf(sample(1_000, 10), sample(2_000, null), sample(3_000, 100),
                sample(3_000, 200), sample(2_500, 300), sample(4_000, 3_300)),
            emptyList(), windowEndMs = 4_000,
        ), VisualMetricMode.IO)
        val read = chart.series.single()
        assertEquals(listOf(null, null, null, null, null, 2_000L),
            chart.points.map { chart.value(it, read) })
    }

    private fun process(
        pid: Long,
        type: ProcessType = ProcessType.GRADLE_WRAPPER,
        projectPath: String? = "/Users/dev/project",
        rss: Long,
        heapLimit: Long?,
        heapUsed: Long? = null,
    ) = GradleProcess(
        pid = pid,
        parentPid = 1,
        type = type,
        commandLine = "java org.gradle.wrapper.GradleWrapperMain build",
        workingDirectory = projectPath,
        projectPath = projectPath,
        cpuPercent = 10.0,
        rssMemoryMb = rss,
        maxHeapMb = heapLimit,
        minHeapMb = null,
        gc = "G1",
        startTimeMs = 1_700_000_000_000,
        status = "RUNNING",
        liveHeap = heapUsed?.let {
            LiveJvmHeap(
                usedMb = it,
                committedMb = it + 16,
                maxMb = heapLimit,
                sampledAtMs = 1_700_000_000_000,
                available = true,
            )
        },
    )
}
