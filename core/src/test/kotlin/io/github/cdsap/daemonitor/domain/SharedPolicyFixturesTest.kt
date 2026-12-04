package io.github.cdsap.daemonitor.domain

import io.github.cdsap.daemonitor.collect.GradleProcessClassifier
import kotlin.test.Test
import kotlin.test.assertEquals

class SharedPolicyFixturesTest {
    @Test
    fun `Go and Kotlin consume the same classification redaction and attribution cases`() {
        val text = checkNotNull(javaClass.getResource("/compatibility/policies.tsv")).readText()
        for (line in text.lineSequence().filter { it.isNotBlank() && !it.startsWith("#") }) {
            val fields = line.split('\t')
            check(fields.size == 4) { "Invalid fixture: $line" }
            val (policy, input, ancestry, expected) = fields
            val actual = when (policy) {
                "classification" -> GradleProcessClassifier.classify(input)?.name
                "redaction" -> Redactor.redactCommandLine(input)
                "source" -> SourceDetector.detect(input.split(','), ancestry.split(',')).name
                else -> error("Unknown policy: $policy")
            }
            assertEquals(expected, actual, line)
        }
    }
}
