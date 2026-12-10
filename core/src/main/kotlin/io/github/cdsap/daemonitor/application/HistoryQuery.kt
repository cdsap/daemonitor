package io.github.cdsap.daemonitor.application

/** Application port for mixed retained build and observation-session history. */
interface HistoryQuery {
    fun searchHistory(query: String, limit: Long = 50L): List<HistoryEntry>
}
