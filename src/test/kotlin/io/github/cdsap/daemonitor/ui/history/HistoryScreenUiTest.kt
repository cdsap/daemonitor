package io.github.cdsap.daemonitor.ui.history

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.requestFocus
import androidx.compose.ui.test.runComposeUiTest
import androidx.compose.ui.test.runSkikoComposeUiTest
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.Density
import kotlin.test.assertTrue
import io.github.cdsap.daemonitor.domain.model.Build
import io.github.cdsap.daemonitor.domain.model.BuildTool
import io.github.cdsap.daemonitor.domain.model.FinalStatus
import io.github.cdsap.daemonitor.domain.model.Source
import io.github.cdsap.daemonitor.persistence.AppearancePreference
import io.github.cdsap.daemonitor.ui.common.WatcherTheme
import kotlin.test.Test

@OptIn(ExperimentalTestApi::class)
class HistoryScreenUiTest {

    private fun sampleBuild(
        buildId: String = "b1",
        projectPath: String = "/Users/dev/my-app",
        status: FinalStatus = FinalStatus.SUCCESS,
        source: Source = Source.TERMINAL,
        agent: String? = "Claude Code",
        tool: BuildTool = BuildTool.GRADLE,
        logSnippet: String? = null,
    ) = Build(
        buildId = buildId,
        daemonPid = 1234,
        daemonIdentity = "uid-1",
        commandLine = null,
        workingDirectory = projectPath,
        projectPath = projectPath,
        startTimeMs = 1_700_000_000_000,
        endTimeMs = 1_700_000_030_000,
        durationSeconds = 30.0,
        peakMemoryMb = 2048,
        avgMemoryMb = 1500,
        peakCpuPercent = 80.0,
        inferredSource = source,
        finalStatus = status,
        logSnippet = logSnippet,
        agent = agent,
        agentProvider = "Anthropic",
        tool = tool,
    )

    @Test
    fun `started timestamp includes minutes without ellipsis at default window size`() =
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            val build = sampleBuild().copy(
                startTimeMs = java.time.ZonedDateTime.of(
                    2026, 11, 25, 14, 51, 32, 0, java.time.ZoneId.systemDefault(),
                ).toInstant().toEpochMilli(),
            )
            setContent {
                WatcherTheme {
                    HistoryScreen(HistoryUiState(builds = listOf(build), isEmptyResult = false), {}, {})
                }
            }
            onNodeWithText("Nov 25 14:51").assertIsDisplayed()
            val layouts = mutableListOf<TextLayoutResult>()
            onNodeWithTag("history-started-b1", useUnmergedTree = true).performSemanticsAction(SemanticsActions.GetTextLayoutResult) {
                it(layouts)
            }
            kotlin.test.assertEquals(1, layouts.size)
            val layout = layouts.single()
            kotlin.test.assertTrue(layout.getLineRight(0) <= layout.size.width)
            kotlin.test.assertEquals("Nov 25 14:51".length, layout.getLineEnd(0, visibleEnd = true))
            kotlin.test.assertFalse(layouts.single().isLineEllipsized(0))
        }

    @Test
    fun `bazel UUID detail title ellipsizes before the status badge at default window size`() =
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            val build = sampleBuild(buildId = "a08a35af-1a07-4345-a7ed-0239c4d748ce", tool = BuildTool.BAZEL)
            setContent {
                WatcherTheme {
                    HistoryScreen(HistoryUiState(builds = listOf(build), isEmptyResult = false), {}, {})
                }
            }
            onNodeWithText("my-app").performClick()
            val layouts = mutableListOf<TextLayoutResult>()
            onNodeWithTag("history-detail-title").assertIsDisplayed()
                .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
            kotlin.test.assertEquals(1, layouts.size)
            kotlin.test.assertEquals(androidx.compose.ui.text.style.TextOverflow.Ellipsis, layouts.single().layoutInput.overflow)
            val title = onNodeWithTag("history-detail-title").fetchSemanticsNode().boundsInRoot
            val status = onAllNodesWithText("success").onLast().assertIsDisplayed().fetchSemanticsNode().boundsInRoot
            kotlin.test.assertTrue(title.right <= status.left)
            onNodeWithText("Bazel build ${build.buildId}").assertExists()
        }

    @Test
    fun `a build row renders project, status pill and agent`() = runComposeUiTest {
        val state = HistoryUiState(builds = listOf(sampleBuild()), isEmptyResult = false)
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                HistoryScreen(state, onProject = {}, onTimeRange = {})
            }
        }

        onNodeWithText("my-app").assertExists()      // project (leaf of the path)
        onNodeWithText("success").assertExists()     // colored status pill
        onNodeWithText("Claude Code").assertExists() // agent label
    }

    @Test
    fun `ide build rows suppress stale stored agent labels`() = runComposeUiTest {
        val state = HistoryUiState(
            builds = listOf(sampleBuild().copy(inferredSource = Source.IDE)),
            isEmptyResult = false,
        )
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                HistoryScreen(state, onProject = {}, onTimeRange = {})
            }
        }

        onNodeWithText("IDE").assertExists()
        onNodeWithText("Claude Code").assertDoesNotExist()
    }

    @Test
    fun `empty result shows the empty state`() = runComposeUiTest {
        val state = HistoryUiState(builds = emptyList(), isEmptyResult = true)
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }
        onNodeWithText(
            "No builds match the current filters. Gradle rows come from daemon logs; Bazel rows appear when command.profile.gz or BEP is in reach.",
        ).assertExists()
        onNodeWithText(
            "Gradle from daemon logs; Bazel when command.profile.gz or BEP is in reach (Daemonitor never enables BEP).",
        ).assertExists()
    }

    @Test
    fun `bazel tool filter empty state is honest about profile and BEP`() = runComposeUiTest {
        val state = HistoryUiState(
            filter = HistoryFilter(tool = ToolFilter.BAZEL),
            builds = emptyList(),
            isEmptyResult = true,
        )
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }
        onNodeWithText(
            "No Bazel builds match the current filters. Bazel history appears when command.profile.gz or BEP is in reach (Daemonitor never enables BEP).",
        ).assertExists()
    }

    @Test
    fun `xcode tool filter empty state explains xcodebuild capture`() = runComposeUiTest {
        val state = HistoryUiState(
            filter = HistoryFilter(tool = ToolFilter.XCODE),
            builds = emptyList(),
            isEmptyResult = true,
        )
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }
        onNodeWithText(
            "No Xcode builds match the current filters. History is captured from observed xcodebuild runs.",
        ).assertExists()
    }

    @Test
    fun `gradle tool filter empty state does not mention bazel retention`() = runComposeUiTest {
        val state = HistoryUiState(
            filter = HistoryFilter(tool = ToolFilter.GRADLE),
            builds = emptyList(),
            isEmptyResult = true,
        )
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }
        onNodeWithText("No Gradle builds match the current filters. History is filled from Gradle daemon logs.").assertExists()
    }

    @Test
    fun `kotlin tool filter empty state names the daemon log property`() = runComposeUiTest {
        val state = HistoryUiState(
            filter = HistoryFilter(tool = ToolFilter.KOTLIN),
            builds = emptyList(),
            isEmptyResult = true,
        )
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }
        onNodeWithText(
            "No Kotlin compilations match the current filters. A Kotlin daemon records a row when its command line names -Dkotlin.daemon.log.path.",
        ).assertExists()
    }

    @Test
    fun `kotlin compile detail is not labeled as a gradle build`() = runComposeUiTest {
        val compile = sampleBuild(
            buildId = "kotlin:7:1",
            projectPath = "/ws/app",
            source = Source.UNKNOWN,
            agent = null,
            tool = BuildTool.KOTLIN,
            logSnippet = "Starting compilation with args: -module-name app",
        )
        val state = HistoryUiState(builds = listOf(compile), isEmptyResult = false)
        setContent { WatcherTheme(appearance = AppearancePreference.DARK) { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("app").performClick()
        waitForIdle()
        onNodeWithText("Kotlin compile detail").assertIsDisplayed()
        onNodeWithText("Kotlin compile kotlin:7:1", substring = true).assertIsDisplayed()
        onNodeWithText("Starting compilation with args: -module-name app", substring = true).assertExists()
        onNodeWithText("Gradle build detail").assertDoesNotExist()
        onNodeWithText("Gradle daemon log excerpt", substring = true).assertDoesNotExist()
    }

    @Test
    fun `tool chips render and report the clicked tool`() = runComposeUiTest {
        val state = HistoryUiState(builds = listOf(sampleBuild()), isEmptyResult = false)
        var clicked: ToolFilter? = null
        setContent {
            WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}, onTool = { clicked = it }) }
        }

        onNodeWithText("All").assertExists()
        onNodeWithText("Gradle").assertExists()
        onNodeWithText("Bazel").assertExists()
        onNodeWithText("Bazel").performClick()
        kotlin.test.assertEquals(ToolFilter.BAZEL, clicked)
    }

    @Test
    fun `bazel row detail has no gradle daemon log excerpt or agent rows`() = runComposeUiTest {
        val bazel = sampleBuild(
            buildId = "bz1",
            projectPath = "/ws/app",
            source = Source.BEP,
            agent = null,
            tool = BuildTool.BAZEL,
        )
        val state = HistoryUiState(builds = listOf(bazel), isEmptyResult = false)
        setContent { WatcherTheme(appearance = AppearancePreference.DARK) { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("BEP").assertExists() // source pill in the row
        onNodeWithText("ws/app".substringAfterLast('/')).assertExists()
        onNodeWithText("app").performClick()
        waitForIdle()

        onNodeWithText("Bazel build detail").assertIsDisplayed()
        onNodeWithText("Bazel build bz1", substring = true).assertIsDisplayed()
        onNodeWithText("No failure snippet retained for this Bazel build.").assertExists()
        onNodeWithText("Gradle daemon log excerpt", substring = true).assertDoesNotExist()
        onNodeWithText("No Gradle daemon log", substring = true).assertDoesNotExist()
        onNodeWithText("Agent").assertDoesNotExist()
        onNodeWithText("LLM provider").assertDoesNotExist()
    }

    @Test
    fun `bazel detail shows retained failure snippet`() = runComposeUiTest {
        val bazel = sampleBuild(
            buildId = "bz2",
            projectPath = "/ws/app",
            source = Source.BEP,
            agent = null,
            tool = BuildTool.BAZEL,
            status = FinalStatus.FAILED,
            logSnippet = "ERROR: //app:lib failed",
        )
        val state = HistoryUiState(builds = listOf(bazel), isEmptyResult = false)
        setContent { WatcherTheme(appearance = AppearancePreference.DARK) { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("app").performClick()
        waitForIdle()
        onNodeWithText("ERROR: //app:lib failed", substring = true).assertExists()
        onNodeWithText("No failure snippet retained for this Bazel build.").assertDoesNotExist()
    }

    @Test
    fun `bazel detail renders phase timings action cache memory deltas and agent`() = runComposeUiTest {
        val bazel = sampleBuild(
            buildId = "bz3",
            projectPath = "/ws/app",
            source = Source.BEP,
            agent = "Claude Code",
            tool = BuildTool.BAZEL,
        ).copy(
            bazelProfile = io.github.cdsap.daemonitor.domain.model.BazelProfileSummary(
                bazelVersion = "8.1.1",
                phaseSeconds = mapOf("Analysis" to 99.0, "Execution" to 98.0),
                criticalPathSeconds = 3.2,
                criticalPathComponents = 7,
            ),
            bazelDetails = io.github.cdsap.daemonitor.domain.model.BazelDetailsSummary(
                bazelVersion = "8.1.1",
                analysisPhaseMs = 1_500,
                executionPhaseMs = 8_200,
                actionsExecuted = 55,
                remoteCacheHits = 40,
                localCacheHits = 10,
                localCacheMisses = 5,
                usedHeapPostBuildBytes = 314_572_800,
                workerCount = 2,
                testsTotal = 6,
                testsPassed = 5,
                testsFailed = 1,
                testsCached = 2,
            ),
            windowSummaries = listOf(
                io.github.cdsap.daemonitor.domain.model.BazelWindowSummary(
                    pid = 1234,
                    processType = "BAZEL_SERVER",
                    sampleCount = 4,
                    firstRssMb = 900,
                    peakRssMb = 1400,
                    lastRssMb = 1080,
                    deltaRssMb = 180,
                    firstHeapUsedMb = 300,
                    lastHeapUsedMb = 420,
                    deltaHeapUsedMb = 120,
                    deltaTotalGcCount = 5,
                ),
            ),
        )
        val state = HistoryUiState(builds = listOf(bazel), isEmptyResult = false)
        setContent { WatcherTheme(appearance = AppearancePreference.DARK) { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("app").performClick()
        waitForIdle()

        onNodeWithText("Bazel build detail").assertIsDisplayed()
        onNodeWithText("Phase timings").assertExists()
        onNodeWithText("1.5 s").assertExists()
        onNodeWithText("8.2 s").assertExists()
        onNodeWithText("99.0 s").assertDoesNotExist()
        onNodeWithText("98.0 s").assertDoesNotExist()
        onNodeWithText("Action cache").assertExists()
        onNodeWithText("40").assertExists()
        onNodeWithText("Memory & GC deltas").assertExists()
        onNodeWithText("900 → 1080 MB (+180 MB, peak 1400 MB)").assertExists()
        onNodeWithText("300 → 420 MB (+120 MB)").assertExists()
        onNodeWithText("+5 collections").assertExists()
        onNodeWithText("Workers & tests").assertExists()
        onNodeWithText("6 total (5 passed, 1 failed, 2 cached)").assertExists()
        onNodeWithText("(Anthropic)").assertExists()
    }

    @Test
    fun `bazel CPU-only timing retains profile phases and optional evidence`() = runComposeUiTest {
        val bazel = sampleBuild(tool = BuildTool.BAZEL).copy(
            bazelProfile = io.github.cdsap.daemonitor.infrastructure.telemetry.BazelBuildTelemetryParser.parseProfile(
                """{"phase_seconds":{"Loading":1.0,"Analysis":2.0,"Execution":3.0},"critical_path_seconds":2.5,"peak_counters":{"Memory usage (heap)/used":84.5}}""",
            ),
            bazelDetails = io.github.cdsap.daemonitor.infrastructure.telemetry.BazelBuildTelemetryParser.parseDetails(
                null, null, null,
                """{"timing":{"cpu_ms":4200},"test_totals":{"total":3,"flaky":1,"timeout":2},"diagnostics":{"abort_reason":"USER_INTERRUPTED"}}""",
            ),
        )
        setContent { WatcherTheme { HistoryScreen(HistoryUiState(builds = listOf(bazel)), {}, {}) } }
        onNodeWithText("my-app").performClick()
        for (phase in listOf("Loading", "Analysis", "Execution", "Critical path", "CPU time")) {
            onNodeWithText(phase).assertExists()
        }
        onNodeWithText("1.0 s").assertExists()
        onNodeWithText("2.0 s").assertExists()
        onNodeWithText("3.0 s").assertExists()
        onNodeWithText("2.5 s").assertExists()
        onNodeWithText("4.2 s").assertExists()
        onNodeWithText("3 total (1 flaky, 2 timeout)").assertExists()
        onNodeWithText("Abort reason").assertExists()
        onNodeWithText("USER_INTERRUPTED").assertExists()
        onNodeWithText("Profile peak counters").assertExists()
        onNodeWithText("Memory usage (heap)/used").assertExists()
        onNodeWithText("84.5").assertExists()
    }

    @Test
    fun `bazel wall-only timing retains profile phases without inventing test counts`() = runComposeUiTest {
        val bazel = sampleBuild(tool = BuildTool.BAZEL).copy(
            bazelProfile = io.github.cdsap.daemonitor.domain.model.BazelProfileSummary(
                phaseSeconds = mapOf("Loading" to 1.0, "Analysis" to 2.0, "Execution" to 3.0),
                criticalPathSeconds = 2.5,
            ),
            bazelDetails = io.github.cdsap.daemonitor.domain.model.BazelDetailsSummary(wallTimeMs = 5000, testsTotal = 3),
        )
        setContent { WatcherTheme { HistoryScreen(HistoryUiState(builds = listOf(bazel)), {}, {}) } }
        onNodeWithText("my-app").performClick()
        for (phase in listOf("Loading", "Analysis", "Execution", "Critical path", "Wall time")) {
            onNodeWithText(phase).assertExists()
        }
        onNodeWithText("3 total").assertExists()
        onNodeWithText("flaky", substring = true).assertDoesNotExist()
        onNodeWithText("timeout", substring = true).assertDoesNotExist()
        onNodeWithText("Abort reason").assertDoesNotExist()
        onNodeWithText("Profile peak counters").assertDoesNotExist()
    }

    @Test
    fun `bazel partial test totals retain measured zero`() = runComposeUiTest {
        val bazel = sampleBuild(tool = BuildTool.BAZEL).copy(
            bazelDetails = io.github.cdsap.daemonitor.infrastructure.telemetry.BazelBuildTelemetryParser.parseDetails(
                null, null, null, """{"test_totals":{"passed":0,"flaky":0,"timeout":0}}""",
            ),
        )
        setContent { WatcherTheme { HistoryScreen(HistoryUiState(builds = listOf(bazel)), {}, {}) } }
        onNodeWithText("my-app").performClick()
        onNodeWithText("0 passed, 0 flaky, 0 timeout").assertExists()
    }

    @Test
    fun `xcode row detail has no gradle daemon log section`() = runComposeUiTest {
        val build = sampleBuild(tool = BuildTool.XCODE)
        val state = HistoryUiState(builds = listOf(build), isEmptyResult = false)
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("my-app").performClick()
        waitForIdle()

        onNodeWithText("Xcode build b1").assertIsDisplayed()
        onNodeWithText("Gradle daemon log excerpt", substring = true).assertDoesNotExist()
        onNodeWithText("No Gradle daemon log", substring = true).assertDoesNotExist()
        onNodeWithText("unavailable (not retained)").assertIsDisplayed()
        onNodeWithText("Peak observed RSS (legacy)").assertIsDisplayed()
        onAllNodesWithText("2048 MB").onLast().assertIsDisplayed()
        onNodeWithText("not sampled (<2s)").assertDoesNotExist()
    }

    @Test
    fun `xcode persisted session detail keeps process identity metrics coverage and mixed history`() =
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            val summary = io.github.cdsap.daemonitor.infrastructure.telemetry.BuildSessionSummaryParser.parse(
                """{"schema_version":"daemonitor.observation.v1","session_id":"x1",
                  "observed_process_count":2,"max_parallelism":2,"total_peak_rss_mb":500,
                  "total_peak_footprint_bytes":424673280,"total_cpu_seconds":1.25,"total_disk_read_bytes":0,
                  "concurrent_overlap":true,
                  "processes":[
                    {"pid":42,"start_time_ms":100,"type":"XCODE_BUILD","association":"confirmed",
                     "sample_count":2,"peak_rss_mb":300,"cpu_seconds":0,"disk_read_bytes":0},
                    {"pid":42,"start_time_ms":200,"type":"XCODE_BUILD_SERVICE","association":"ambiguous",
                     "sample_count":1,"peak_rss_mb":400}],
                  "roles":[{"role":"XCODE_BUILD","observed_processes":1,"max_parallelism":1,
                    "peak_rss_mb":300,"disk_read_bytes":0}]}
                """.trimIndent(), "x1",
            )!!
            val builds = listOf(
                sampleBuild(buildId = "x1", tool = BuildTool.XCODE, projectPath = "/ws/xcode").copy(sessionSummary = summary),
                sampleBuild(buildId = "g1", projectPath = "/ws/gradle"),
                sampleBuild(buildId = "bz1", tool = BuildTool.BAZEL, projectPath = "/ws/bazel"),
            )
            setContent { WatcherTheme { HistoryScreen(HistoryUiState(builds = builds), {}, {}) } }
            onNodeWithText("xcode").performClick()
            onNodeWithText("Xcode build x1").assertIsDisplayed()
            onNodeWithText("XCODE_BUILD · PID 42 · start 100").performScrollTo().assertIsDisplayed()
            onNodeWithText("confirmed").assertExists()
            onNodeWithText("XCODE_BUILD_SERVICE · PID 42 · start 200").performScrollTo().assertIsDisplayed()
            onNodeWithText("ambiguous").assertExists()
            onNodeWithText("Session rollup").performScrollTo().assertIsDisplayed()
            onNodeWithText("500 MB").performScrollTo().assertIsDisplayed()
            onNodeWithText("405 MB").assertExists()
            onNodeWithText("424673280 bytes").assertDoesNotExist()
            onNodeWithText("1.25 s").assertExists()
            onAllNodesWithText("0 B").onFirst().assertExists()
            onNodeWithText("0 bytes").assertDoesNotExist()
            onAllNodesWithText("1/2 observed processes").onFirst().assertExists()
            onNodeWithText("Role: XCODE_BUILD").performScrollTo().assertIsDisplayed()
            onAllNodesWithText("1/1 observed processes").onLast().performScrollTo().assertIsDisplayed()
            onNodeWithText("Gradle daemon log excerpt", substring = true).assertDoesNotExist()
            onNodeWithText("No Gradle daemon log", substring = true).assertDoesNotExist()
            onNodeWithText("700 MB").assertDoesNotExist()
            onNodeWithText("gradle").performClick()
            onNodeWithText("Gradle build g1").assertIsDisplayed()
            onNodeWithText("No Gradle daemon log captured for this build window.").assertExists()
            onNodeWithTag("xcode-session-details").assertDoesNotExist()
            onNodeWithText("bazel").performClick()
            onNodeWithText("Bazel build bz1").assertIsDisplayed()
            onNodeWithText("No Gradle daemon log", substring = true).assertDoesNotExist()
        }

    @Test
    fun `xcode empty observation is unsampled while observed zero is measured`() = runComposeUiTest {
        val parser = io.github.cdsap.daemonitor.infrastructure.telemetry.BuildSessionSummaryParser
        val empty = parser.parse("""{"schema_version":"daemonitor.observation.v1","session_id":"empty",
            "processes":[],"total_peak_rss_mb":0}""", "empty")!!
        val zero = parser.parse("""{"schema_version":"daemonitor.observation.v1","session_id":"zero",
            "processes":[{"pid":1,"start_time_ms":10,"sample_count":1,"peak_rss_mb":0}],
            "observed_process_count":1,"total_peak_rss_mb":0,"total_cpu_seconds":0,
            "total_disk_read_bytes":0,"max_parallelism":1}""", "zero")!!
        val builds = listOf(
            sampleBuild("empty", "/ws/empty", tool = BuildTool.XCODE).copy(sessionSummary = empty),
            sampleBuild("zero", "/ws/zero", tool = BuildTool.XCODE).copy(sessionSummary = zero),
        )
        setContent { WatcherTheme { HistoryScreen(HistoryUiState(builds = builds), {}, {}) } }
        onNodeWithText("empty").performClick()
        onAllNodesWithText("not sampled").onFirst().assertExists()
        onNodeWithText("0 MB").assertDoesNotExist()
        onNodeWithText("zero").performClick()
        onNodeWithText("0.00 s").performScrollTo().assertIsDisplayed()
        onNodeWithText("0 B").assertExists()
        onNodeWithText("0 bytes").assertDoesNotExist()
        onAllNodesWithText("0 MB").onLast().assertExists()
        onAllNodesWithText("unavailable").onFirst().assertExists()
        onNodeWithText("not sampled").assertDoesNotExist()
    }

    @Test
    fun `gradle row detail keeps the daemon log excerpt and agent rows`() = runComposeUiTest {
        val state = HistoryUiState(builds = listOf(sampleBuild()), isEmptyResult = false)
        setContent { WatcherTheme(appearance = AppearancePreference.DARK) { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("my-app").performClick()
        waitForIdle()
        onNodeWithText("Gradle build detail").assertIsDisplayed()
        onNodeWithText("Gradle daemon log excerpt", substring = true).assertExists()
        onNodeWithText("No Gradle daemon log captured for this build window.").assertExists()
        onNodeWithText("Agent").assertExists()
        onNodeWithText("LLM provider").assertExists()
    }

    @Test
    fun `gradle row detail shows the captured daemon log`() = runComposeUiTest {
        val build = sampleBuild(logSnippet = "Starting Gradle build")
        val state = HistoryUiState(builds = listOf(build), isEmptyResult = false)
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        onNodeWithText("my-app").performClick()
        waitForIdle()

        onNodeWithText("Gradle daemon log excerpt", substring = true).assertExists()
        onNodeWithText("Starting Gradle build", substring = true).assertExists()
        onNodeWithText("No Gradle daemon log", substring = true).assertDoesNotExist()
    }

    @Test
    fun `time filters show the retention presets`() = runComposeUiTest {
        val state = HistoryUiState(builds = listOf(sampleBuild()), isEmptyResult = false)
        setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }

        listOf(7, 15, 30, 60, 90).forEach { days ->
            onNodeWithText("$days days").assertExists()
        }
        onNodeWithText("Today").assertDoesNotExist()
        onNodeWithText("Last 24 hours").assertDoesNotExist()
    }

    @Test
    fun `arrow keys cycle the selected build and show its detail`() = runComposeUiTest {
        val builds = listOf(
            sampleBuild(buildId = "b1", projectPath = "/Users/dev/alpha"),
            sampleBuild(buildId = "b2", projectPath = "/Users/dev/beta", status = FinalStatus.FAILED),
            sampleBuild(buildId = "b3", projectPath = "/Users/dev/gamma", status = FinalStatus.INTERRUPTED),
        )
        val state = HistoryUiState(builds = builds, isEmptyResult = false)
        setContent {
            WatcherTheme(appearance = AppearancePreference.DARK) {
                HistoryScreen(state, onProject = {}, onTimeRange = {})
            }
        }

        val list = onNodeWithTag("history-build-list")
        list.requestFocus()
        waitForIdle()
        list.performKeyInput {
            keyDown(Key.DirectionDown)
            keyUp(Key.DirectionDown)
        }
        waitForIdle()
        onNodeWithText("Gradle build b1", substring = true).assertExists()

        list.performKeyInput {
            keyDown(Key.DirectionDown)
            keyUp(Key.DirectionDown)
        }
        waitForIdle()
        onNodeWithText("Gradle build b2", substring = true).assertExists()

        list.performKeyInput {
            keyDown(Key.DirectionUp)
            keyUp(Key.DirectionUp)
        }
        waitForIdle()
        onNodeWithText("Gradle build b1", substring = true).assertExists()

        list.performKeyInput {
            keyDown(Key.DirectionUp)
            keyUp(Key.DirectionUp)
        }
        waitForIdle()
        onNodeWithText("Gradle build b3", substring = true).assertExists()
    }

    @Test
    fun `history filters stay readable at the width beside the left rail`() = runSkikoComposeUiTest(Size(948f, 760f), Density(1f)) {
        val state = HistoryUiState(builds = listOf(sampleBuild()), isEmptyResult = false)
        setContent {
            WatcherTheme {
                HistoryScreen(state, onProject = {}, onTimeRange = {}, onTool = {})
            }
        }

        val width = 948f
        listOf("90 days", "All projects").forEach { label ->
            val bounds = onNodeWithText(label).fetchSemanticsNode().boundsInRoot
            assertTrue(bounds.left >= 0f && bounds.right <= width + 1f, "$label clipped: $bounds")
        }
        val project = onNodeWithTag("history-filter-project").fetchSemanticsNode().boundsInRoot
        assertTrue(project.left >= 0f && project.right <= width + 1f, "PROJECT clipped: $project")
        assertTrue(project.width >= 40f, "PROJECT squeezed to a letter: $project")
        val duration = onNodeWithText("DURATION").fetchSemanticsNode().boundsInRoot
        val status = onNodeWithText("STATUS").fetchSemanticsNode().boundsInRoot
        assertTrue(duration.height <= status.height + 1f, "DURATION wrapped: $duration vs $status")
    }

    @Test
    fun `history started timestamp and long bazel uuid header fit cleanly at 1180x760`() = runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
        val bazel = sampleBuild(
            buildId = "a08a35af-1a07-4345-9f8e-1234567890ab",
            projectPath = "/private/tmp/bazel-app",
            source = Source.BEP,
            agent = null,
            tool = BuildTool.BAZEL,
        )
        val state = HistoryUiState(builds = listOf(bazel), isEmptyResult = false)
        setContent {
            WatcherTheme {
                HistoryScreen(state, onProject = {}, onTimeRange = {})
            }
        }

        val startedHeader = onNodeWithText("STARTED").fetchSemanticsNode().boundsInRoot
        assertTrue(startedHeader.width >= 100f, "STARTED column too narrow at 1180dp: $startedHeader")
        onNodeWithText("bazel-app").performClick()
        waitForIdle()

        val titleBounds = onNodeWithText("Bazel build a08a35af-1a07-4345-9f8e-1234567890ab").fetchSemanticsNode().boundsInRoot
        assertTrue(titleBounds.right <= 1180f, "Build detail title overflowed viewport: $titleBounds")
    }

    @Test
    fun `status and source pills have enough room for completed and terminal at 1180x760`() {
        val builds = listOf(
            sampleBuild(buildId = "g1", projectPath = "/ws/gradle-app", status = FinalStatus.SUCCESS, source = Source.TERMINAL),
            sampleBuild(buildId = "b1", projectPath = "/ws/bazel-app", status = FinalStatus.COMPLETED_NO_OUTCOME, source = Source.PROFILE, tool = BuildTool.BAZEL),
        )
        val state = HistoryUiState(builds = builds, isEmptyResult = false)
        runSkikoComposeUiTest(Size(1180f, 760f), Density(1f)) {
            setContent { WatcherTheme { HistoryScreen(state, onProject = {}, onTimeRange = {}) } }
            val completedBounds = onNodeWithText("completed").fetchSemanticsNode().boundsInRoot
            val terminalBounds = onNodeWithText("terminal").fetchSemanticsNode().boundsInRoot
            assertTrue(completedBounds.width >= 55f, "completed pill too narrow at 1180dp: $completedBounds")
            assertTrue(terminalBounds.width >= 44f, "terminal pill too narrow at 1180dp: $terminalBounds")
        }
    }
}
