package io.github.cdsap.daemonitor.domain

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import java.util.Locale
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ProcessFormattersTest {
    @Test
    fun `uptime boundaries and future start`() {
        for ((seconds, expected) in listOf(-1L to "0s", 45L to "45s", 723L to "12m 03s", 11220L to "3h 07m", 187200L to "2d 4h")) {
            assertEquals(expected, formatUptime(0, seconds * 1000))
        }
    }

    @Test
    fun `bytes use binary thresholds and stable decimal separator`() {
        val original = Locale.getDefault()
        try {
            Locale.setDefault(Locale.GERMANY)
            for ((bytes, expected) in listOf(0L to "0 B", 1023L to "1023 B", 1024L to "1.0 KB", 1572864L to "1.5 MB", 1073741824L to "1.0 GB")) {
                assertEquals(expected, formatBytes(bytes))
            }
        } finally {
            Locale.setDefault(original)
        }
    }

    @Test
    fun `compact bytes match cli session units`() {
        val original = Locale.getDefault()
        try {
            Locale.setDefault(Locale.GERMANY)
            assertEquals("0 B", formatCompactBytes(0))
            assertEquals("405 MB", formatCompactBytes(405L * 1024L * 1024L))
            assertEquals("1 GB", formatCompactBytes(1024L * 1024L * 1024L))
            assertEquals("1.5 GB", formatCompactBytes((1.5 * 1024.0 * 1024.0 * 1024.0).toLong()))
            assertEquals("n/a", formatCompactBytes(-1))
        } finally {
            Locale.setDefault(original)
        }
    }

    @Test
    fun `project basename supports both separators and roots`() {
        assertEquals("demo", projectBasename(" /work/demo/ "))
        assertEquals("demo", projectBasename("C:\\work\\demo\\"))
        assertEquals("/", projectBasename("/"))
        assertNull(projectBasename(" "))
        assertNull(projectBasename(null))
    }

    @Test
    fun `process labels remain shared across displays`() {
        assertEquals("Bazel server", ProcessType.BAZEL_SERVER.displayLabel())
        assertEquals("Unknown Gradle worker", ProcessType.UNKNOWN_GRADLE_WORKER.displayLabel())
    }

    @Test
    fun `xcode service cwd does not become a project label`() {
        for (type in listOf(ProcessType.XCODE_BUILD_SERVICE, ProcessType.XCODE_COMPILER, ProcessType.XCODE_TOOL)) {
            val process = GradleProcess(
                pid = 7, parentPid = 1, type = type, commandLine = "service", workingDirectory = "/Applications/Xcode.app/Contents/MacOS",
                projectPath = null, cpuPercent = null, rssMemoryMb = 1, maxHeapMb = null, minHeapMb = null,
                gc = null, startTimeMs = 100, status = "RUNNING",
            )
            assertNull(displayProjectLabel(process))
            assertEquals("App.xcodeproj", displayProjectLabel(process.copy(projectPath = "/work/App.xcodeproj")))
        }
    }
}
