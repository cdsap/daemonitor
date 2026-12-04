package io.github.cdsap.daemonitor

import io.github.cdsap.daemonitor.application.PollMonitoring
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.withContext
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class MonitoringServiceTest {
    @Test
    fun `repeated start keeps one owner and stop joins its cleanup before restart`() = runTest {
        val service = MonitoringService(
            pollAction = { PollMonitoring.PollResult(emptyList(), emptyList(), false) },
            ioDispatcher = UnconfinedTestDispatcher(testScheduler),
        )
        val cleanupEntered = CompletableDeferred<Unit>()
        val releaseCleanup = CompletableDeferred<Unit>()
        var starts = 0
        var cleanedUp = false
        val tick: suspend () -> Unit = {
            starts++
            try {
                awaitCancellation()
            } finally {
                withContext(NonCancellable) {
                    cleanupEntered.complete(Unit)
                    releaseCleanup.await()
                    cleanedUp = true
                }
            }
        }
        try {
            service.start(backgroundScope, tick)
            service.start(backgroundScope, tick)
            assertEquals(1, starts, "repeated start must not replace in-flight work")
            val stopping = launch { service.stop() }
            cleanupEntered.await()
            service.start(backgroundScope, tick)
            runCurrent()
            assertEquals(1, starts, "start during teardown must not create another owner")
            assertFalse(stopping.isCompleted)
            stopping.cancel()
            runCurrent()
            assertFalse(stopping.isCompleted, "cancelled shutdown must still join borrowed-resource users")
            releaseCleanup.complete(Unit)
            stopping.join()
            assertTrue(cleanedUp)
            assertEquals(null, service.boundScope)
            service.start(backgroundScope) { starts++; awaitCancellation() }
            assertEquals(2, starts, "restart after joined stop must work")
        } finally {
            releaseCleanup.complete(Unit)
            service.stop()
        }
    }

    @Test
    fun `poll returns the poll action result`() = runTest {
        val expected = PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = true)
        val service = MonitoringService(
            pollAction = { expected },
            ioDispatcher = UnconfinedTestDispatcher(testScheduler),
        )
        assertEquals(expected, service.poll())
    }

    @Test
    fun `pollSafely reports failures without throwing`() = runTest {
        val service = MonitoringService(
            pollAction = { error("secret") },
            ioDispatcher = UnconfinedTestDispatcher(testScheduler),
        )
        var failureType: String? = null
        service.pollSafely(
            onFailure = { failureType = it::class.simpleName },
        )
        assertEquals("IllegalStateException", failureType)
    }

    @Test
    fun `start loops until stop joins in-flight work`() = runTest {
        val dispatcher = UnconfinedTestDispatcher(testScheduler)
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        var stillRunning = false
        val service = MonitoringService(
            pollAction = {
                entered.complete(Unit)
                release.await()
                stillRunning = true
                PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false)
            },
            ioDispatcher = dispatcher,
            pollInterval = 1.milliseconds,
        )
        try {
            service.start(backgroundScope) {
                service.pollSafely()
            }
            withTimeout(5_000) { entered.await() }
            withTimeout(5_000) { service.stop() }
            assertFalse(stillRunning)
        } finally {
            release.cancel()
            runCatching { service.stop() }
        }
    }

    @Test
    fun `successful pollSafely invokes onResult`() = runTest {
        val expected = PollMonitoring.PollResult(emptyList(), emptyList(), buildsChanged = false)
        val service = MonitoringService(pollAction = { expected })
        var seen: PollMonitoring.PollResult? = null
        service.pollSafely(onResult = { seen = it })
        assertEquals(expected, seen)
        assertTrue(seen != null)
    }
}
