package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.DaemonLog
import io.github.cdsap.daemonitor.application.DaemonLogLine
import io.github.cdsap.daemonitor.application.DaemonLogSource
import io.github.cdsap.daemonitor.collect.DaemonLogWatcher
import java.io.IOException
import java.nio.file.Path

/** Only the desktop host resolves the bookmark. The Go child owns process samples. */
internal object StoreLogs : DaemonLogSource {
    enum class Action(val code: Int) { RESTORE(0), CHOOSE(1), DISCONNECT(2) }

    private val loaded by lazy {
        val resources = Path.of(System.getProperty("compose.application.resources.dir"))
        System.load(resources.parent.parent.resolve("Frameworks/libDaemonitorLogs.dylib").toString())
    }
    fun loadBridge() { loaded }
    private external fun access(action: Int): String?
    private var watcher: DaemonLogWatcher? = null

    fun update(action: Action): String {
        if (action == Action.RESTORE && connected()) return "Gradle logs connected"
        val path = try {
            loaded
            access(action.code)
        } catch (_: UnsatisfiedLinkError) {
            return "Log access unavailable"
        }
        if (action == Action.DISCONNECT) {
            synchronized(this) { watcher = null }
        } else if (path != null) {
            if (path.isEmpty()) return "Choose a readable daemon folder"
            synchronized(this) { watcher = DaemonLogWatcher(Path.of(path).parent) }
        }
        return if (connected()) "Gradle logs connected" else "Gradle logs disconnected"
    }

    @Synchronized fun connected() = watcher != null

    @Synchronized override fun discover(): List<DaemonLog> = try {
        watcher?.discover().orEmpty()
    } catch (_: IOException) {
        emptyList()
    }

    @Synchronized override fun readNewLines(log: DaemonLog): List<DaemonLogLine> = try {
        watcher?.readNewLines(log).orEmpty()
    } catch (_: IOException) {
        emptyList()
    }

    @Synchronized override fun tailFor(log: DaemonLog) = watcher?.tailFor(log).orEmpty()
}
