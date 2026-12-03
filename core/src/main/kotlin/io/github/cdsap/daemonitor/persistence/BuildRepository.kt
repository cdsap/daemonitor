package io.github.cdsap.daemonitor.persistence

import io.github.cdsap.daemonitor.application.BuildHistoryReader
import io.github.cdsap.daemonitor.application.BuildQuery
import io.github.cdsap.daemonitor.domain.model.Build

/** Port for build history persistence and queries. */
interface BuildRepository : BuildHistoryReader, BuildQuery {
    fun save(build: Build)

    companion object {
        const val DEFAULT_QUERY_LIMIT = 50L
    }
}
