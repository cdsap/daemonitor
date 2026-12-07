package io.github.cdsap.daemonitor.ui.live

import io.github.cdsap.daemonitor.application.ProcessTimeline
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

data class ProcessLifecycleFilter(
    val durationMs: Long = 30 * 60 * 1000L,
    val hostId: String = "",
    val role: String = "",
    val ecosystem: String = "",
    val instanceId: String = "",
    val sessionId: String = "",
)

data class ProcessLifecycleState(
    val timeline: ProcessTimeline? = null,
    val loading: Boolean = false,
    val error: String? = null,
)

class ProcessLifecycleViewModel {
    private var generation = 0L
    private val mutableState = MutableStateFlow(ProcessLifecycleState())
    val state = mutableState.asStateFlow()
    fun begin(): Long {
        generation++
        mutableState.value = ProcessLifecycleState(loading = true)
        return generation
    }
    fun complete(request: Long, timeline: ProcessTimeline?, error: String?) {
        if (request == generation) mutableState.value = ProcessLifecycleState(timeline = timeline, error = error)
    }
    fun invalidate() {
        generation++
        mutableState.value = ProcessLifecycleState(error = "Core connection changed; reconnect required")
    }
}
