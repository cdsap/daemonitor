package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.domain.model.GradleProcess

/** Public read of a `/v1/processes` body. The parser object stays internal to this module. */
fun parseGoCoreProcesses(json: String): List<GradleProcess> = GoCoreSnapshotParser.parseProcesses(json)
