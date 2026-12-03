package io.github.cdsap.daemonitor.domain

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.LiveJvmHeap
import io.github.cdsap.daemonitor.domain.model.ProcessRuntime
import io.github.cdsap.daemonitor.domain.model.ProcessType
import java.util.Locale

/**
 * Shared Live/CLI labels so unavailable, zero, and not-yet-sampled metrics stay distinct
 * (issue #186). CPU needs a prior poll for a delta sample; live heap is only probed for
 * Gradle/Kotlin/Bazel server daemons.
 */
object LiveMetricLabels {
    /** Compact table/CLI CPU when no prior poll exists yet. */
    const val CPU_SAMPLING_COMPACT = "…"

    /** Detail-panel CPU when no prior poll exists yet. */
    const val CPU_SAMPLING_DETAIL = "sampling…"

    /** Compact table/CLI live-heap when missing. Distinct from [CPU_SAMPLING_COMPACT]. */
    const val HEAP_UNAVAILABLE_COMPACT = "n/a"

    const val HEAP_UNAVAILABLE_DETAIL = "unavailable"

    fun cpuCompact(cpuPercent: Double?): String =
        cpuPercent?.let { String.format(Locale.ROOT, "%.0f%%", it) } ?: CPU_SAMPLING_COMPACT

    /** Fixed-width CLI cell matching `%3.0f%%`. */
    fun cpuCli(cpuPercent: Double?): String =
        cpuPercent?.let { String.format(Locale.ROOT, "%3.0f%%", it) } ?: "  $CPU_SAMPLING_COMPACT"

    fun cpuDetail(cpuPercent: Double?): String =
        cpuPercent?.let { String.format(Locale.ROOT, "%.0f%%", it) } ?: CPU_SAMPLING_DETAIL

    fun liveHeapUsedCompact(liveHeap: LiveJvmHeap?): String =
        liveHeap?.takeIf { it.available }?.usedMb?.let { "$it MB" } ?: HEAP_UNAVAILABLE_COMPACT

    fun liveHeapUsedDetail(liveHeap: LiveJvmHeap?, type: ProcessType): String {
        liveHeap?.takeIf { it.available }?.usedMb?.let { return "$it MB" }
        return if (isLiveHeapProbedType(type)) {
            HEAP_UNAVAILABLE_DETAIL
        } else {
            "$HEAP_UNAVAILABLE_DETAIL (not probed for ${unprobedTypePhrase(type)})"
        }
    }

    fun liveHeapUsedDetail(process: GradleProcess): String {
        process.liveHeap?.takeIf { it.available }?.usedMb?.let { return "$it MB" }
        if (process.runtime == ProcessRuntime.NATIVE) {
            return "not applicable (native process)"
        }
        return if (isLiveHeapProbed(process)) {
            HEAP_UNAVAILABLE_DETAIL
        } else {
            "$HEAP_UNAVAILABLE_DETAIL (not probed for ${unprobedTypePhrase(process.type)})"
        }
    }

    fun isLiveHeapProbed(process: GradleProcess): Boolean =
        process.runtime == ProcessRuntime.JVM && isLiveHeapProbedType(process.type)

    fun isJvmProcess(process: GradleProcess): Boolean =
        process.runtime == ProcessRuntime.JVM

    fun isLiveHeapProbedType(type: ProcessType): Boolean = when (type) {
        // Matches cored poll.ShouldProbeLiveHeap for Bazel + daemon JVMs. Gradle workers stay
        // unprobed on the Desktop Attach path (issue #159) even though cored may probe them.
        ProcessType.GRADLE_DAEMON,
        ProcessType.KOTLIN_DAEMON,
        ProcessType.KOTLIN_TOOLCHAIN,
        ProcessType.BAZEL_SERVER,
        ProcessType.BAZEL_TEST,
        ProcessType.BAZEL_WORKER,
        -> true
        else -> false
    }

    fun isJvmProcessType(type: ProcessType): Boolean = when (type) {
        ProcessType.XCODE_BUILD,
        ProcessType.XCODE_BUILD_SERVICE,
        ProcessType.XCODE_COMPILER,
        ProcessType.XCODE_TOOL,
        -> false
        else -> true
    }

    private fun unprobedTypePhrase(type: ProcessType): String = when (type) {
        ProcessType.GRADLE_WRAPPER -> "wrappers"
        ProcessType.TEST_WORKER -> "Gradle test workers"
        ProcessType.GRADLE_WORKER -> "Gradle workers"
        ProcessType.UNKNOWN_GRADLE_WORKER -> "unknown Gradle workers"
        ProcessType.XCODE_BUILD -> "native Xcode builds"
        ProcessType.XCODE_BUILD_SERVICE -> "native Xcode build services"
        ProcessType.XCODE_COMPILER -> "native Xcode compilers"
        ProcessType.XCODE_TOOL -> "native Xcode tools"
        else -> "non-daemon JVMs"
    }
}
