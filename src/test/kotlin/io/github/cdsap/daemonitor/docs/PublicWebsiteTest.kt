package io.github.cdsap.daemonitor.docs

import java.nio.file.Files
import java.nio.file.Path
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class PublicWebsiteTest {
    private val siteRoot = Path.of("site")
    private val indexHtml = Files.readString(siteRoot.resolve("index.html"))
    private val cliHtml = Files.readString(siteRoot.resolve("cli.html"))
    private val nativeCommandSource = Files.readString(Path.of("cored/internal/command/command.go"))
    private val stylesCss = Files.readString(siteRoot.resolve("styles.css"))
    private val appJs = Files.readString(siteRoot.resolve("app.js"))
    private val pagesWorkflow = Files.readString(Path.of(".github/workflows/pages.yml"))
    private val readme = Files.readString(Path.of("README.md"))

    @Test
    fun `landing page files and screenshots are checked in`() {
        listOf(
            "index.html",
            "cli.html",
            "styles.css",
            "app.js",
            "assets/favicon.png",
            "assets/icon-192.png",
            "assets/live-monitor.png",
            "assets/process-visual.png",
            "assets/build-history.png",
            "assets/cli-monitor.png",
        ).forEach { relativePath ->
            val path = siteRoot.resolve(relativePath)
            assertTrue(Files.isRegularFile(path), "$relativePath should exist under site/")
            assertTrue(Files.size(path) > 0L, "$relativePath should not be empty")
        }

        listOf(
            "live-monitor.png",
            "process-visual.png",
            "build-history.png",
            "cli-monitor.png",
        ).forEach { filename ->
            val docsImage = Path.of("docs/images").resolve(filename)
            val siteImage = siteRoot.resolve("assets").resolve(filename)
            assertTrue(
                Files.mismatch(docsImage, siteImage) == -1L,
                "site/assets/$filename should match docs/images/$filename",
            )
        }
    }

    @Test
    fun `landing page covers hero features privacy download and metadata`() {
        listOf(
            "Daemonitor — Activity Monitor for Gradle, Bazel, Kotlin Toolchain, and Xcode builds",
            "meta name=\"description\"",
            "property=\"og:title\"",
            "property=\"og:description\"",
            "property=\"og:image\"",
            "rel=\"icon\"",
            "Activity Monitor for Gradle, Bazel, Kotlin Toolchain, and Xcode builds",
            "local Activity Monitor for Gradle, Bazel, Kotlin Toolchain, and Xcode builds",
            "Bazel servers, tests, and workers",
            "Kotlin Toolchain CLI",
            "kotlin build|test|run",
            "xcodebuild",
            "never enables BEP itself",
            "Download desktop app",
            "Install CLI",
            "macOS · Windows · Linux",
            "id=\"surfaces\"",
            "Desktop app and CLI",
            "surface-block",
            "id=\"features\"",
            "Live Monitor",
            "Visual timelines",
            "id=\"cli\"",
            "CLI",
            "brew install daemonitor-cli",
            "No JDK required",
            "Native Go binary",
            "Bubble Tea TUI",
            "Grouped Gradle daemon and Bazel server hierarchy with fold/expand controls",
            "Press <code>v</code> to group",
            "daemonitor-cored",
            "separate packaged JVM application",
            "Build History",
            "id=\"mcp\"",
            "MCP",
            "id=\"gradle-plugin\"",
            "Gradle plugin",
            "Why a plugin",
            "observation session",
            "io.github.cdsap.daemonitor",
            "id=\"privacy\"",
            "Privacy",
            "No telemetry",
            "id=\"download\"",
            "https://github.com/cdsap/daemonitor/releases/latest",
            "assets/live-monitor.png",
            "assets/process-visual.png",
            "assets/build-history.png",
            "assets/cli-monitor.png",
            "href=\"cli.html\"",
            "MIT",
            "fonts.googleapis.com",
        ).forEach { required ->
            assertTrue(indexHtml.contains(required), "index.html should include: $required")
        }

        assertTrue(
            readme.contains("### Gradle plugin"),
            "README should document why the Gradle plugin exists",
        )
        assertTrue(
            readme.contains("per-build"),
            "README Gradle plugin section should state the per-build purpose",
        )

        assertFalse(
            indexHtml.contains("feature-kicker"),
            "Landing page should not use uppercase marketing kickers",
        )
        assertFalse(
            indexHtml.contains("Choose the view that fits your machine."),
            "Landing page should avoid punchy period-headings",
        )

        assertTrue(
            indexHtml.contains("alt=\"Daemonitor Live Monitor"),
            "Live Monitor screenshot should have meaningful alt text",
        )
        assertTrue(
            indexHtml.contains("alt=\"Daemonitor Visual tab"),
            "Visual screenshot should have meaningful alt text",
        )
        assertTrue(
            indexHtml.contains("alt=\"Daemonitor Build History"),
            "Build History screenshot should have meaningful alt text",
        )
        assertTrue(
            indexHtml.contains("alt=\"Daemonitor CLI"),
            "CLI screenshot should have meaningful alt text",
        )
        assertFalse(
            indexHtml.contains("Needs JDK 21"),
            "Landing page CLI section should not describe the retired Kotlin JDK requirement",
        )
    }

    @Test
    fun `cli reference documents the native command and option contract`() {
        val nativeCommands = listOf(
            "daemonitor-cli top",
            "daemonitor-cli ps",
            "daemonitor-cli history",
            "daemonitor-cli builds",
            "daemonitor-cli logs [pid]",
            "daemonitor-cli health",
        )
        val nativeOptions = listOf(
            "--socket PATH",
            "--poll-interval DURATION",
            "--no-color",
            "--no-autostart",
            "--json",
            "--help",
            "--version",
        )

        listOf(
            "CLI options",
            "daemonitor-cli",
            "thin client",
            "daemonitor-cored",
            "NO_COLOR",
            "automatically",
            "daemonitor-cli ps --json",
            "brew install daemonitor-cli",
            "no JDK required",
            "assets/cli-monitor.png",
            "Press",
            "Interactive monitor",
            "Interactive monitor key bindings",
            "Toggle flat rows and grouped process hierarchy",
            "Collapse or expand the selected group",
            "RSS, CPU, PID, type, uptime, project, heap used, heap committed, and Xmx",
            "Pause or resume automatic refresh",
            "retained daemon-log tail",
            "restore the terminal",
            "very narrow or short windows",
            "TTY-only",
        ).plus(nativeCommands).plus(nativeOptions).forEach { required ->
            assertTrue(cliHtml.contains(required), "cli.html should include: $required")
        }

        listOf("top", "ps", "history", "builds", "logs", "health").forEach { command ->
            assertTrue(
                nativeCommandSource.contains("\"$command\": true"),
                "command.go should register native command: $command",
            )
        }
        nativeOptions.forEach { option ->
            assertTrue(
                nativeCommandSource.contains(option),
                "command.go should define native option shown on the website: $option",
            )
        }
        assertTrue(
            nativeCommandSource.contains("NO_COLOR"),
            "command.go should honor NO_COLOR",
        )

        listOf("--plain", "--collect-only", "--db", "--core-socket", "--retention").forEach { retired ->
            assertFalse(cliHtml.contains(retired), "cli.html should not document retired option: $retired")
        }
        assertFalse(cliHtml.contains("JDK 21"), "CLI reference should not require JDK 21")
        assertFalse(cliHtml.contains("href=\"/"), "Absolute root hrefs break under /daemonitor/")
        assertFalse(cliHtml.contains("src=\"/"), "Absolute root src paths break under /daemonitor/")
    }

    @Test
    fun `download links do not hardcode a release version`() {
        val versionPattern = Regex("""Daemonitor-\d+\.\d+\.\d+""")
        assertFalse(
            versionPattern.containsMatchIn(indexHtml),
            "Landing page must not hardcode a Daemonitor release version",
        )
        assertFalse(
            versionPattern.containsMatchIn(cliHtml),
            "CLI options page must not hardcode a Daemonitor release version",
        )
        assertFalse(
            versionPattern.containsMatchIn(appJs),
            "Landing page JavaScript must not hardcode a Daemonitor release version",
        )
        assertTrue(
            indexHtml.contains("href=\"https://github.com/cdsap/daemonitor/releases/latest\""),
            "Download CTAs should point at the latest GitHub Release",
        )
    }

    @Test
    fun `site supports themes reduced motion and avoids third-party tracking`() {
        assertTrue(stylesCss.contains("prefers-color-scheme"))
        assertTrue(stylesCss.contains("prefers-reduced-motion"))
        assertTrue(stylesCss.contains("IBM Plex Sans"))
        assertTrue(stylesCss.contains("IBM Plex Mono"))
        assertTrue(stylesCss.contains("system-ui"))
        assertTrue(stylesCss.contains(".options-table"))

        listOf(
            "googletagmanager",
            "google-analytics",
            "gtag(",
            "analytics.js",
            "plausible.io",
            "segment.com",
            "hotjar",
            "facebook.net",
        ).forEach { tracker ->
            assertFalse(
                indexHtml.lowercase().contains(tracker),
                "Landing page must not include tracker reference: $tracker",
            )
            assertFalse(
                cliHtml.lowercase().contains(tracker),
                "CLI page must not include tracker reference: $tracker",
            )
            assertFalse(
                appJs.lowercase().contains(tracker),
                "Landing page JavaScript must not include tracker reference: $tracker",
            )
        }
    }

    @Test
    fun `pages workflow deploys the static site from main`() {
        listOf(
            "name: Deploy GitHub Pages",
            "branches: [main]",
            "workflow_dispatch:",
            "pages: write",
            "id-token: write",
            "actions/upload-pages-artifact@56afc609e74202658d3ffba0e8f6dda462b719fa # v3",
            "actions/deploy-pages@d6db90164ac5ed86f2b6aed7e0febac5b3c0c03e # v4",
            "name: github-pages",
            "page_url",
            "cp docs/images/live-monitor.png",
            "site/cli.html",
            "docs/images/cli-monitor.png",
        ).forEach { required ->
            assertTrue(pagesWorkflow.contains(required), "pages.yml should include: $required")
        }
    }

    @Test
    fun `README links to the public website`() {
        assertTrue(
            readme.contains("https://cdsap.github.io/daemonitor/"),
            "README should link to the GitHub Pages site",
        )
    }

    @Test
    fun `asset references stay relative for the repository Pages subpath`() {
        assertFalse(indexHtml.contains("href=\"/"), "Absolute root hrefs break under /daemonitor/")
        assertFalse(indexHtml.contains("src=\"/"), "Absolute root src paths break under /daemonitor/")
        assertTrue(indexHtml.contains("href=\"styles.css\""))
        assertTrue(indexHtml.contains("src=\"app.js\""))
        assertTrue(indexHtml.contains("href=\"assets/favicon.png\""))
    }
}
