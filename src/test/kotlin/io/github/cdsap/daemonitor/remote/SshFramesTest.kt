package io.github.cdsap.daemonitor.remote

import io.github.cdsap.daemonitor.application.isStrictSshFailure
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue
import kotlin.test.fail

class SshFramesTest {
    @Test
    fun `no response within three seconds fails the read and stops ssh`() {
        assertEquals(3_000L, SshFrames.READ_TIMEOUT_MS)
        val process = ProcessBuilder(listOf("/bin/sh", "-c", "sleep 30")).start()
        val frames = SshFrames(process)
        val started = System.nanoTime()
        try {
            val error = runCatching { frames.get("/v1/health") }.exceptionOrNull() ?: fail("read should fail")
            val elapsedMs = (System.nanoTime() - started) / 1_000_000
            assertTrue(elapsedMs in 2_500..4_500, "elapsed $elapsedMs")
            assertEquals(SshFrames.TIMED_OUT, error.message)
            assertFalse(error.message.orEmpty().contains("PRIVATE KEY"))
            process.waitFor(2, TimeUnit.SECONDS)
            assertFalse(process.isAlive)
        } finally {
            frames.close()
        }
    }

    @Test
    fun `close ends a blocked read and the ssh process does not remain`() {
        val process = ProcessBuilder(listOf("/bin/sh", "-c", "sleep 30")).start()
        val frames = SshFrames(process)
        val started = CountDownLatch(1)
        val finished = CountDownLatch(1)
        val failure = AtomicReference<Throwable>()
        val worker = Thread {
            started.countDown()
            try {
                frames.get("/v1/health")
            } catch (error: Throwable) {
                failure.set(error)
            } finally {
                finished.countDown()
            }
        }
        worker.isDaemon = true
        worker.start()
        try {
            assertTrue(started.await(2, TimeUnit.SECONDS))
            Thread.sleep(200)
            val closedAt = System.nanoTime()
            frames.close()
            assertTrue(finished.await(2, TimeUnit.SECONDS))
            val elapsedMs = (System.nanoTime() - closedAt) / 1_000_000
            assertTrue(elapsedMs < 1_500, "close took $elapsedMs ms")
            process.waitFor(1, TimeUnit.SECONDS)
            assertFalse(process.isAlive)
            assertFalse(failure.get()?.message.orEmpty().contains("PRIVATE KEY"))
        } finally {
            frames.close()
            worker.join(1_000)
        }
    }

    @Test
    fun `a missing remote core surfaces the dial error`() {
        val process = ProcessBuilder(
            listOf(
                "/bin/sh",
                "-c",
                "echo 'dial unix /tmp/daemonitor.sock: connect: no such file or directory' >&2; exit 1",
            ),
        ).start()
        val frames = SshFrames(process)
        try {
            val error = runCatching { frames.get("/v1/health") }.exceptionOrNull() ?: fail("read should fail")
            val message = error.message.orEmpty()
            assertTrue(message.contains("dial unix /tmp/daemonitor.sock: connect: no such file or directory"), message)
            assertFalse(message.contains("PRIVATE KEY"))
        } finally {
            frames.close()
        }
    }

    @Test
    fun `host key and auth errors stay visible past the old stderr cap`() {
        val phrases = listOf(
            "Host key verification failed.",
            "WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!",
            "Permission denied (publickey).",
        )
        for (phrase in phrases) {
            val banner = "x".repeat(1_000)
            val process = ProcessBuilder(
                listOf("/bin/sh", "-c", "printf '%s\\n%s\\n' '$banner' '$phrase' >&2; exit 1"),
            ).start()
            val frames = SshFrames(process)
            try {
                val error = runCatching { frames.get("/v1/health") }.exceptionOrNull() ?: fail("read should fail")
                val message = error.message.orEmpty()
                assertTrue(phrase in message, message)
                assertTrue(message.length > 512, message)
                assertTrue(isStrictSshFailure(message), message)
                assertFalse(message.contains("PRIVATE KEY"))
            } finally {
                frames.close()
            }
        }
    }
}
