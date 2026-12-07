package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.ProcessTimelineQuery
import java.nio.file.Files
import java.nio.file.Path
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue

class GoCoreTimelineTest {
    private val fixture get() = Files.readString(Path.of("../docs/specs/fixtures/process-timeline-v1.json"))

    @Test
    fun `desktop preserves shared native evidence and concurrent session ambiguity`() {
        val timeline = parseTimeline(fixture)
        assertEquals(listOf("host:42:10", "host:42:150"), timeline.lanes.map { it.instanceId })
        val first = timeline.lanes.first()
        assertEquals(10, first.createTimeMs)
        assertEquals(100, first.firstObservedMs)
        assertEquals(100, first.lastObservedMs)
        assertEquals(200, first.disappearanceDetectedMs)
        assertEquals(listOf("ambiguous", "ambiguous"), first.relationships.map { it.association })
        assertEquals(listOf("a", "b"), first.relationships.map { it.sessionId })
        assertEquals("disappeared", first.state)
        assertEquals("process_poll", first.events.first().source)
        assertEquals("GRADLE_DAEMON", first.events.first().processType)
        assertEquals(first.instanceId, first.events.first().instanceId)
        assertEquals("active", timeline.lanes.last().state)
        assertNull(timeline.lanes.last().disappearanceDetectedMs)
        assertTrue("intervals_between_observations_unknown" in timeline.limitations)
    }

    @Test
    fun `local and forwarded sources request equivalent host scoped evidence`() {
        val paths = mutableListOf<String>()
        fun source() = GoCoreProcessSource(GoCoreIpc { path ->
            paths += path
            if (path == "/v1/health") """{"host_id":"host"}""" else fixture
        })
        val query = ProcessTimelineQuery(sinceMs = 50, untilMs = 300, limit = 100)
        assertEquals(source().timeline(query), source().timeline(query.copy(hostId = "host")))
        val requests = paths.filter { it.startsWith("/v1/processes/timeline?") }
        assertEquals(2, requests.size)
        assertEquals(requests[0], requests[1])
        assertTrue("host_id=host" in requests[0])
    }

    @Test
    fun `unsupported or mixed identity and oversized evidence fails closed`() {
        assertFailsWith<IllegalArgumentException> { parseTimeline(fixture.replace("\"schema_version\": 1", "\"schema_version\": 2")) }
        assertFailsWith<IllegalArgumentException> { parseTimeline(fixture.replace("host:42:150", "other:42:150")) }
        assertFailsWith<IllegalArgumentException> { parseTimeline(fixture.replace("\"limit\":100", "\"limit\":1")) }
        assertFailsWith<IllegalArgumentException> { GoCoreProcessSource(GoCoreIpc { fixture }).timeline(ProcessTimelineQuery(hostId = "other", sinceMs = 50, untilMs = 300, limit = 100)) }
        assertFailsWith<IllegalArgumentException> { ProcessTimelineQuery(sinceMs = 1, untilMs = Long.MAX_VALUE).validate() }
    }
}
