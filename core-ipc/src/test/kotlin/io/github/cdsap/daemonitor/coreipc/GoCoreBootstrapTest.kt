package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.config.RetentionPolicy
import java.io.ByteArrayOutputStream
import java.io.PrintStream
import java.nio.file.Files
import java.util.concurrent.TimeUnit
import kotlin.io.path.Path
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

class GoCoreBootstrapTest {
    @Test
    fun `direct packaging continues to resolve the resources executable`() {
        val dir = Files.createTempDirectory("direct-resources")
        val property = "compose.application.resources.dir"
        val previous = System.getProperty(property)
        try {
            val executable = dir.resolve(daemonitorCoredBinaryName())
            Files.writeString(executable, "direct executable").toFile().setExecutable(true)
            System.setProperty(property, dir.toString())
            assertEquals(executable, findDaemonitorCoredBinary())
        } finally {
            if (previous == null) System.clearProperty(property) else System.setProperty(property, previous)
            dir.toFile().deleteRecursively()
        }
    }

    @Test
    fun `oversized endpoint fails before probing or starting a core`() {
        org.junit.jupiter.api.Assumptions.assumeFalse(System.getProperty("os.name").startsWith("Windows"))
        val failure = assertFailsWith<IllegalArgumentException> {
            resolveGoCore(
                GoCorePreference.PreferGo, Path("/unused.db"),
                defaultDatabase = Path("/unused.db"), defaultSocket = Path("/" + "界".repeat(60)),
                fetch = { _, _ -> error("must not fetch") },
                findBinary = { error("must not find binary") },
                startCore = { _, _, _, _ -> error("must not start") },
            )
        }
        assertTrue(failure.message!!.contains("shorter"))
    }

    @Test
    fun `polling succeeds immediately without sleeping`() {
        val clock = PollingClock()
        var checks = 0

        assertTrue(pollUntil(100, clock::nanoTime, clock::sleep) { ++checks == 1 })

        assertEquals(1, checks)
        assertTrue(clock.sleeps.isEmpty())
    }

    @Test
    fun `polling succeeds after repeated sleeps`() {
        val clock = PollingClock()
        var checks = 0

        assertTrue(pollUntil(200, clock::nanoTime, clock::sleep) { ++checks == 3 })

        assertEquals(3, checks)
        assertEquals(listOf(50L, 50L), clock.sleeps)
    }

    @Test
    fun `polling times out after full intervals with a final check`() {
        val clock = PollingClock()
        var checks = 0

        assertFalse(pollUntil(75, clock::nanoTime, clock::sleep) {
            checks++
            false
        })

        assertEquals(3, checks)
        assertEquals(listOf(50L, 50L), clock.sleeps)
    }

    @Test
    fun `zero timeout checks predicate once without sleeping`() {
        for (result in listOf(false, true)) {
            val clock = PollingClock()
            var checks = 0

            assertEquals(result, pollUntil(0, clock::nanoTime, clock::sleep) {
                checks++
                result
            })

            assertEquals(1, checks)
            assertTrue(clock.sleeps.isEmpty())
        }
    }

    @Test
    fun `polling can succeed on final check exactly at deadline`() {
        val clock = PollingClock()
        val deadline = clock.nanoTime() + TimeUnit.MILLISECONDS.toNanos(100)
        var checks = 0

        assertTrue(pollUntil(100, clock::nanoTime, clock::sleep) {
            checks++
            clock.nanoTime() == deadline
        })

        assertEquals(3, checks)
        assertEquals(listOf(50L, 50L), clock.sleeps)
    }

    @Test
    fun `polling propagates interrupted sleep without another predicate check`() {
        val interruption = InterruptedException("interrupted polling")
        var checks = 0

        val thrown = assertFailsWith<InterruptedException> {
            pollUntil(100, nanoTime = { 0L }, sleep = { throw interruption }) {
                checks++
                false
            }
        }

        assertSame(interruption, thrown)
        assertEquals(1, checks)
    }

    @Test
    fun `health wait wrappers use opposite health predicates`() {
        val socket = Files.createTempFile("cored-wait", ".sock")
        try {
            for (healthy in listOf(false, true)) {
                val fetch: (java.nio.file.Path, String) -> String = { _, _ ->
                    if (healthy) """{"status":"ok"}""" else """{"status":"unavailable"}"""
                }
                assertEquals(healthy, waitForGoCoreHealthy(socket, fetch, 0))
                assertEquals(!healthy, waitForGoCoreStopped(socket, fetch, 0))
            }
        } finally {
            Files.deleteIfExists(socket)
        }
    }

    private class PollingClock {
        private var nowNanos = TimeUnit.SECONDS.toNanos(10)
        val sleeps = mutableListOf<Long>()

        fun nanoTime(): Long = nowNanos

        fun sleep(milliseconds: Long) {
            sleeps += milliseconds
            nowNanos += TimeUnit.MILLISECONDS.toNanos(milliseconds)
        }
    }

    @Test
    fun `jvm collector preference skips go`() {
        val result = resolveGoCore(
            preference = GoCorePreference.JvmCollector,
            databasePath = Path("/tmp/watcher.db"),
            findBinary = { error("should not look up binary") },
            startCore = { _, _, _, _ -> error("should not start") },
        )
        assertNull(result.wiring.processSource)
        assertFalse(result.startedCore)
    }

    @Test
    fun `prefer go uses healthy socket without starting when retention matches`() {
        val dir = Files.createTempDirectory("cored-healthy")
        val sock = dir.resolve("cored.sock")
        Files.createFile(sock)
        val days = 15L
        val retentionMs = days * RetentionPolicy.MILLIS_PER_DAY
        val paths = mutableListOf<String>()
        val result = resolveGoCore(
            preference = GoCorePreference.PreferGo,
            databasePath = Path("/tmp/watcher.db"),
            retentionDays = days,
            defaultDatabase = Path("/tmp/watcher.db"),
            defaultSocket = sock,
            fetch = { _, path ->
                paths += path
                """{"status":"ok","db_path":"/tmp/watcher.db","retention_ms":$retentionMs,"pid":4242,"host_id":"host","core_instance_id":"instance","storage_id":"storage"}"""
            },
            findBinary = { error("should not look up binary") },
            startCore = { _, _, _, _ -> error("should not start") },
            stopCore = { _, _ -> error("should not stop") },
        )
        val processSource = assertNotNull(result.wiring.processSource)
        processSource.currentProcesses()
        assertTrue(result.wiring.banner!!.contains("Go core"))
        assertFalse(result.startedCore)
        assertTrue(paths.containsAll(listOf("/v1/health", "/v1/processes")))
    }

    @Test
    fun `prefer go starts cored with settings retention then attaches`() {
        val error = ByteArrayOutputStream()
        var started = false
        var startedDays: Long? = null
        val sock = Files.createTempDirectory("cored-boot").resolve("cored.sock")
        val result = resolveGoCore(
            preference = GoCorePreference.PreferGo,
            databasePath = Path("/tmp/watcher.db"),
            retentionDays = 30,
            defaultDatabase = Path("/tmp/other.db"),
            defaultSocket = sock,
            error = PrintStream(error),
            fetch = { path, _ ->
                if (!started || path != sock) error("unreachable")
                """{"status":"ok","retention_ms":${30 * RetentionPolicy.MILLIS_PER_DAY},"pid":1}"""
            },
            findBinary = { Path("/usr/bin/true") },
            startCore = { _, socket, _, days ->
                Files.createFile(socket)
                started = true
                startedDays = days
                true
            },
            waitHealthyMs = 500,
        )
        assertNotNull(result.wiring.processSource)
        assertTrue(result.startedCore)
        assertEquals(30L, startedDays)
        assertTrue(error.toString().contains("Starting daemonitor-cored"))
    }

    @Test
    fun `legacy core retention mismatch never authorizes stopping a reported local pid`() {
        val error = ByteArrayOutputStream()
        val sock = Files.createTempDirectory("cored-mismatch").resolve("cored.sock")
        Files.createFile(sock)
        var stoppedPid: Long? = null
        var startedDays: Long? = null
        var healthy = true
        val result = resolveGoCore(
            preference = GoCorePreference.PreferGo,
            databasePath = Path("/tmp/watcher.db"),
            retentionDays = 15,
            defaultDatabase = Path("/tmp/watcher.db"),
            defaultSocket = sock,
            error = PrintStream(error),
            fetch = { _, _ ->
                if (!healthy) error("stopped")
                if (startedDays != null) {
                    """{"status":"ok","db_path":"/tmp/watcher.db","retention_ms":${15 * RetentionPolicy.MILLIS_PER_DAY},"pid":100}"""
                } else {
                    // Old 1.3.0 cored: 24h, no retention_ms field → treat as mismatch
                    """{"status":"ok","db_path":"/tmp/watcher.db","pid":99}"""
                }
            },
            findBinary = { Path("/usr/bin/true") },
            startCore = { _, _, _, days ->
                startedDays = days
                healthy = true
                true
            },
            stopCore = { _, pid ->
                stoppedPid = pid
                healthy = false
                true
            },
            waitHealthyMs = 500,
        )
        assertNotNull(result.wiring.processSource)
        assertFalse(result.startedCore)
        assertNull(stoppedPid)
        assertNull(startedDays)
        assertFalse(error.toString().contains("retention mismatch"))
    }

    @Test
    fun `prefer go falls back to jvm when binary missing`() {
        val error = ByteArrayOutputStream()
        val sock = Path("/tmp/missing-cored-${System.nanoTime()}.sock")
        val result = resolveGoCore(
            preference = GoCorePreference.PreferGo,
            databasePath = Path("/tmp/watcher.db"),
            defaultSocket = sock,
            error = PrintStream(error),
            fetch = { _, _ -> error("no socket") },
            findBinary = { null },
            startCore = { _, _, _, _ -> error("should not start") },
        )
        assertNull(result.wiring.processSource)
        assertTrue(error.toString().contains("JVM collector"))
    }
}
