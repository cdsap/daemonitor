package io.github.cdsap.daemonitor

import java.nio.file.Files
import java.nio.file.Path
import kotlin.io.path.name
import kotlin.io.path.readText
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class WorkflowSecurityTest {
    private val workflowDir = Path.of(".github/workflows")

    @Test
    fun `all third-party GitHub Actions are pinned to immutable commit SHAs`() {
        val usesLine = Regex("""^\s*-?\s*uses:\s*(\S+)(.*)$""")
        val pinnedSha = Regex("""^[^@]+@[0-9a-f]{40}$""")

        val workflows = Files.list(workflowDir).use { stream ->
            stream.filter { it.name.endsWith(".yml") || it.name.endsWith(".yaml") }.toList()
        }
        assertTrue(workflows.isNotEmpty(), "Expected workflow files under $workflowDir")

        workflows.forEach { file ->
            readNormalized(file).lineSequence().forEachIndexed { idx, line ->
                val match = usesLine.matchEntire(line) ?: return@forEachIndexed
                val actionRef = match.groupValues[1]
                if (actionRef.startsWith("./")) return@forEachIndexed
                assertTrue(
                    pinnedSha.matches(actionRef),
                    "${file.name}:${idx + 1} uses unpinned action: $actionRef",
                )
            }
        }
    }

    @Test
    fun `release workflow scopes contents write only to publish-assets job`() {
        val release = readNormalized(workflowDir.resolve("release.yml"))
        val beforeJobs = release.substringBefore("\njobs:")
        assertTrue(beforeJobs.contains("permissions:\n  contents: read"), beforeJobs)
        assertFalse(beforeJobs.contains("contents: write"), beforeJobs)

        val jobs = release.substringAfter("\njobs:\n").split(Regex("(?m)^  (?=[a-z0-9-]+:)"))
            .filter { it.isNotBlank() }
        val writeJobs = jobs.filter { it.contains("contents: write") }
            .map { it.substringBefore(":") }
        assertEquals(listOf("publish-assets"), writeJobs)
    }

    @Test
    fun `ci workflow enforces read-only contents permission at top level`() {
        val ci = readNormalized(workflowDir.resolve("ci.yml"))
        val beforeJobs = ci.substringBefore("\njobs:")
        assertTrue(beforeJobs.contains("permissions:\n  contents: read"), beforeJobs)
        assertFalse(ci.contains("contents: write"), ci)
    }

    private fun readNormalized(path: Path): String = path.readText().replace("\r\n", "\n")
}
