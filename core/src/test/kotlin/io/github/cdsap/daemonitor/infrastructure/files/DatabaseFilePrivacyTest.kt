package io.github.cdsap.daemonitor.infrastructure.files

import java.io.InputStream
import java.io.OutputStream
import java.nio.file.Files
import java.util.concurrent.TimeUnit
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class DatabaseFilePrivacyTest {
    @Test
    fun `Store file hardening never launches backup tooling`() {
        val dir = Files.createTempDirectory("store-privacy")
        try {
            LocalDatabaseFilePrivacy(
                startProcess = { error("must not execute external commands") },
                capabilities = io.github.cdsap.daemonitor.distribution.CapabilityPolicy(
                    io.github.cdsap.daemonitor.distribution.DistributionChannel.APP_STORE),
            ).harden(dir.resolve("db"), true)
        } finally { Files.delete(dir) }
    }

    @Test
    fun `stuck backup process is bounded and destroyed`() {
        if (!System.getProperty("os.name").startsWith("Mac", ignoreCase = true)) return
        val process = StuckProcess()
        val failures = mutableListOf<String>()
        val dir = Files.createTempDirectory("privacy")
        try {
            LocalDatabaseFilePrivacy({ process }, 25, failures::add).harden(dir.resolve("db"), true)
            assertEquals(25, process.deadline)
            assertFalse(process.isAlive)
            assertTrue(failures.single().contains("timed out"))
        } finally { Files.delete(dir) }
    }

    @Test
    fun `existing database needs no backup process`() {
        val dir = Files.createTempDirectory("privacy")
        try {
            LocalDatabaseFilePrivacy({ error("must not start backup tooling") }).harden(dir.resolve("db"), false)
        } finally { Files.delete(dir) }
    }

    private class StuckProcess : Process() {
        var deadline = 0L
        private var alive = true
        override fun getOutputStream(): OutputStream = OutputStream.nullOutputStream()
        override fun getInputStream(): InputStream = InputStream.nullInputStream()
        override fun getErrorStream(): InputStream = InputStream.nullInputStream()
        override fun waitFor(): Int = error("unbounded wait")
        override fun waitFor(timeout: Long, unit: TimeUnit): Boolean { deadline = unit.toMillis(timeout); return false }
        override fun exitValue(): Int = if (alive) throw IllegalThreadStateException() else 0
        override fun destroy() { alive = false }
        override fun destroyForcibly(): Process { destroy(); return this }
        override fun isAlive(): Boolean = alive
    }
}
