package io.github.cdsap.daemonitor.coreipc

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class GoCoreDiagnosticsParserTest {
    @Test
    fun `empty diagnostics list stays empty`() {
        val rules = GoCoreSnapshotParser.parseDiagnostics("""{"schema_version":1,"diagnostics":[]}""")
        assertEquals(emptyList(), rules)
    }

    @Test
    fun `parser keeps assessment severity explanation and limitations`() {
        val rules = GoCoreSnapshotParser.parseDiagnostics(
            """{"schema_version":1,"diagnostics":[{"rule_id":"rss_growth","assessment":"DETECTED","severity":"WARNING","explanation":"rss grew","limitations":["missed_short_lived_processes"]}]}""",
        )
        assertEquals(1, rules.size)
        assertEquals("rss_growth", rules[0].ruleId)
        assertEquals("DETECTED", rules[0].assessment)
        assertEquals("WARNING", rules[0].severity)
        assertEquals("rss grew", rules[0].explanation)
        assertEquals(listOf("missed_short_lived_processes"), rules[0].limitations)
    }

    @Test
    fun `missing diagnostics list is an error`() {
        assertFailsWith<IllegalStateException> {
            GoCoreSnapshotParser.parseDiagnostics("""{"schema_version":1}""")
        }
    }
}
