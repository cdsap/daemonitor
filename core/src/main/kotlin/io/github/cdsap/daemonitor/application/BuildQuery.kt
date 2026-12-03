package io.github.cdsap.daemonitor.application

import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.persistence.HistoryRepository

/** Read-only build queries; consumers do not need a save capability. */
interface BuildQuery {
    fun search(query: String, limit: Long = 50L): List<Build>
    fun findByDaemon(pid: Long, limit: Long = 50L): List<Build>
}

/** Explicit reduced-history adapter for callers without observation-session history. */
class BuildOnlyHistory(private val builds: BuildQuery) : HistoryRepository {
    override fun searchHistory(query: String, limit: Long): List<HistoryEntry> =
        builds.search(query, limit).map(::BuildHistoryEntry)
}
