package io.github.cdsap.daemonitor.persistence

import io.github.cdsap.daemonitor.application.HistoryQuery

/** Compatibility contract for history persistence reads. */
interface HistoryRepository : HistoryQuery
