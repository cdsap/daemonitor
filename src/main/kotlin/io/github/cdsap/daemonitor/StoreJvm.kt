package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.HostContextSource
import io.github.cdsap.daemonitor.application.ObservationConnection
import io.github.cdsap.daemonitor.application.ProcessSource
import io.github.cdsap.daemonitor.coreipc.GoCoreProcessSource
import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.LiveJvmHeap
import io.github.cdsap.daemonitor.domain.model.ProcessRuntime
import io.github.cdsap.daemonitor.ui.settings.GradleAccess

/** The bundled collector remains the only process enumerator and persistence owner. */
internal class StoreJvmSource(private val source: GoCoreProcessSource) :
    ProcessSource, HostContextSource by source, ObservationConnection by source, AutoCloseable by source {
    override fun currentProcesses(): List<GradleProcess> {
        val processes = source.currentProcesses()
        return StoreJvm.enrich(processes)
    }
}

internal object StoreJvm {
    private external fun access(action: Int): Int
    private external fun sample(pid: Int, startMs: Long): LongArray?

    @Volatile private var grant: Any? = null

    fun update(action: StoreLogs.Action): GradleAccess {
        grant = null
        val result = try {
            StoreLogs.loadBridge()
            access(action.code)
        } catch (_: UnsatisfiedLinkError) {
            return GradleAccess("JVM monitoring unavailable", false, false)
        }
        if (result == 1) grant = Any()
        val status = when (result) {
            1 -> "JVM folder connected"
            0 -> "JVM monitoring off"
            else -> "Reconnect your readable hsperfdata folder"
        }
        return GradleAccess(status, result == 1)
    }

    fun enrich(processes: List<GradleProcess>): List<GradleProcess> {
        val current = grant ?: return processes
        val enriched = processes.map { process ->
            if (grant === current) process.withStoreCounters(::sample) else process
        }
        return if (current === grant) enriched else processes
    }
}

internal const val PARALLEL_HEAP_REASON = "Parallel GC heap counters can be stale"

internal fun GradleProcess.withStoreCounters(read: (Int, Long) -> LongArray?): GradleProcess {
    if (runtime != ProcessRuntime.JVM || pid !in 1..Int.MAX_VALUE.toLong() || startTimeMs <= 0) return this
    val data = read(pid.toInt(), startTimeMs) ?: return this
    if (data.size != 9 || data[0] < -1) return this
    // Heap, metaspace, young/full counts, young/full ticks, frequency, concurrent count/ticks.
    fun value(index: Int) = data[index].takeIf { it >= 0 }
    val hz = data[6].takeIf { it > 0 }
    fun seconds(index: Int) = hz?.let { value(index)?.toDouble()?.div(it) }
    val young = seconds(4)
    val full = seconds(5)
    return copy(
        liveHeap = if (data[0] == -1L) {
            LiveJvmHeap.unavailable(System.currentTimeMillis(), PARALLEL_HEAP_REASON)
        } else {
            LiveJvmHeap(usedMb = data[0] shr 20, sampledAtMs = System.currentTimeMillis(), available = true)
        },
        metaspaceUsedMb = value(1)?.shr(20),
        youngGcCount = value(2),
        oldGcCount = value(3),
        youngGcTimeMs = young?.times(1000)?.toLong(),
        oldGcTimeMs = full?.times(1000)?.toLong(),
        youngGcTimeSeconds = young,
        fullGcTimeSeconds = full,
        concurrentGcTimeSeconds = seconds(8),
        // HotSpot does not report a single GCT. Concurrent cycles can overlap other activity.
        totalGcTimeSeconds = null,
    )
}
