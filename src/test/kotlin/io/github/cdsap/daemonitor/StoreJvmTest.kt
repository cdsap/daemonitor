package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessRuntime
import io.github.cdsap.daemonitor.domain.model.ProcessType
import kotlin.test.*

class StoreJvmTest {
    private val process = GradleProcess(
        pid = 43, parentPid = 2, startTimeMs = 12345, type = ProcessType.GRADLE_DAEMON,
        commandLine = "", workingDirectory = null, projectPath = null, cpuPercent = null,
        rssMemoryMb = 150, maxHeapMb = 512, minHeapMb = null, gc = null, status = "running",
    )

    @Test fun mapsLocalCountersWithoutAddingOverlappingTimes() {
        val row = process.withStoreCounters { pid, start ->
            assertEquals(43, pid)
            assertEquals(12345L, start)
            longArrayOf(67108864, 4194304, 0, 2, 125, 250, 1000, 3, 500)
        }
        assertEquals(64L, row.liveHeap?.usedMb)
        assertEquals(4L, row.metaspaceUsedMb)
        assertEquals(0L, row.youngGcCount)
        assertEquals(2L, row.oldGcCount)
        assertEquals(125L, row.youngGcTimeMs)
        assertEquals(0.25, row.fullGcTimeSeconds)
        assertEquals(0.5, row.concurrentGcTimeSeconds)
        assertNull(row.totalGcTimeSeconds)
        assertEquals(150L, row.rssMemoryMb)
    }

    @Test fun ignoresNativeProcessesAndInvalidIdentities() {
        for (row in listOf(process.copy(runtime = ProcessRuntime.NATIVE), process.copy(pid = 0),
                process.copy(startTimeMs = 0), process.copy(pid = Long.MAX_VALUE))) {
            assertSame(row, row.withStoreCounters { _, _ -> error("unexpected read") })
        }
    }

    @Test fun parallelGcPreservesCountsWithoutReportingStaleHeap() {
        val row = process.withStoreCounters { _, _ -> longArrayOf(-1, 4194304, 1, 0, 7, 0, 1000, -1, -1) }
        assertEquals(false, row.liveHeap?.available)
        assertNull(row.liveHeap?.usedMb)
        assertEquals(4L, row.metaspaceUsedMb)
        assertEquals(1L, row.youngGcCount)
        assertNull(row.concurrentGcTimeSeconds)
    }

    @Test fun unavailableCountersStayMissing() {
        assertSame(process, process.withStoreCounters { _, _ -> null })
        val row = process.withStoreCounters { _, _ -> longArrayOf(0, -1, -1, -1, 0, 0, 0, -1, -1) }
        assertEquals(0L, row.liveHeap?.usedMb)
        assertNull(row.youngGcCount)
        assertNull(row.youngGcTimeSeconds)
        assertNull(row.metaspaceUsedMb)
    }
}
