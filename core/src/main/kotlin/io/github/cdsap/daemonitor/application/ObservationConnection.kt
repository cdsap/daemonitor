package io.github.cdsap.daemonitor.application

/** A source is bound to one connection and peer incarnation for its entire lifetime. */
interface ObservationConnection {
    val connectionId: String
    val isCurrent: Boolean
}
