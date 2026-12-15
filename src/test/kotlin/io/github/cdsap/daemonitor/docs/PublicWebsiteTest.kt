package io.github.cdsap.daemonitor.docs

import java.nio.file.Files
import java.nio.file.Path
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class PublicWebsiteTest {
    private val websiteRoot = Path.of("website")
    private val contentRoot = websiteRoot.resolve("content")
    private val zensicalConfig = Files.readString(websiteRoot.resolve("zensical.toml"))
    private val pyprojectToml = Files.readString(websiteRoot.resolve("pyproject.toml"))
    private val indexMd = Files.readString(contentRoot.resolve("index.md"))
    private val installationMd = Files.readString(contentRoot.resolve("getting-started/installation.md"))
    private val cliReferenceMd = Files.readString(contentRoot.resolve("reference/cli-commands.md"))
    private val processTypesMd = Files.readString(contentRoot.resolve("reference/process-types.md"))
    private val mcpMd = Files.readString(contentRoot.resolve("integrations/mcp.md"))
    private val extraCss = Files.readString(contentRoot.resolve("stylesheets/extra.css"))
    private val legacyRedirectsJs = Files.readString(contentRoot.resolve("javascripts/legacy-redirects.js"))
    private val cliCompatHtml = Files.readString(contentRoot.resolve("cli.html"))
    private val nativeCommandSource = Files.readString(Path.of("cored/internal/command/command.go"))
    private val docsWorkflow = Files.readString(Path.of(".github/workflows/documentation.yml"))
    private val readme = Files.readString(Path.of("README.md"))

    @Test
    fun `zensical workspace files, branding, and screenshots are checked in`() {
        listOf(
            "pyproject.toml",
            "uv.lock",
            "zensical.toml",
            "README.md",
            "scripts/validate_docs.py",
            "content/index.md",
            "content/cli.html",
            "content/stylesheets/extra.css",
            "content/javascripts/legacy-redirects.js",
            "content/assets/branding/favicon.png",
            "content/assets/branding/logo.png",
            "content/assets/screenshots/desktop/live-monitor.png",
            "content/assets/screenshots/desktop/process-visual.png",
            "content/assets/screenshots/desktop/build-history.png",
            "content/assets/screenshots/tui/cli-monitor.png",
        ).forEach { relativePath ->
            val path = websiteRoot.resolve(relativePath)
            assertTrue(Files.isRegularFile(path), "$relativePath should exist under website/")
            assertTrue(Files.size(path) > 0L, "$relativePath should not be empty")
        }

        val screenshotPairs = listOf(
            "live-monitor.png" to "assets/screenshots/desktop/live-monitor.png",
            "process-visual.png" to "assets/screenshots/desktop/process-visual.png",
            "build-history.png" to "assets/screenshots/desktop/build-history.png",
            "cli-monitor.png" to "assets/screenshots/tui/cli-monitor.png",
        )
        screenshotPairs.forEach { (docsName, siteRelPath) ->
            val docsImage = Path.of("docs/images").resolve(docsName)
            val siteImage = contentRoot.resolve(siteRelPath)
            assertTrue(
                Files.mismatch(docsImage, siteImage) == -1L,
                "website/content/$siteRelPath should match docs/images/$docsName",
            )
        }
    }

    @Test
    fun `zensical configuration preserves identity, base path, and palettes`() {
        listOf(
            "site_name = \"Daemonitor\"",
            "site_url = \"https://cdsap.github.io/daemonitor/\"",
            "site_description = \"Local process monitoring and runtime diagnostics for build-related processes\"",
            "repo_url = \"https://github.com/cdsap/daemonitor\"",
            "docs_dir = \"content\"",
            "site_dir = \"build\"",
            "\"Interfaces\"",
            "\"Supported processes\"",
            "\"Process metrics\"",
            "\"Advanced usage\"",
            "variant = \"classic\"",
            "logo = \"assets/branding/logo.png\"",
            "favicon = \"assets/branding/favicon.png\"",
            "text = \"IBM Plex Sans\"",
            "code = \"IBM Plex Mono\"",
            "scheme = \"default\"",
            "scheme = \"slate\"",
            "\"search.highlight\"",
            "\"content.code.copy\"",
        ).forEach { required ->
            assertTrue(zensicalConfig.contains(required), "zensical.toml should include: $required")
        }
        assertTrue(pyprojectToml.contains("zensical=="), "pyproject.toml should pin zensical")
        assertTrue(extraCss.contains("#28735f"), "extra.css should preserve Daemonitor light brand accent")
        assertTrue(extraCss.contains("#80d5c4"), "extra.css should preserve Daemonitor dark brand accent")
    }

    @Test
    fun `documentation homepage introduces Daemonitor around process monitoring`() {
        listOf(
            "Track CPU, memory and build activity",
            "changelog/index.md",
            "guides/ssh-connections.md",
            "brew install daemonitor-cli",
            "daemonitor-cli",
            "daemonitor-cored",
            "assets/screenshots/desktop/live-monitor.png",
            "assets/screenshots/tui/cli-monitor.png",
            "getting-started/installation.md",
            "getting-started/quick-start.md",
            "reference/metrics/index.md",
            "build-systems/gradle.md",
            "build-systems/bazel/index.md",
            "build-systems/xcode.md",
            "build-systems/kotlin-toolchain.md",
            "integrations/gradle-plugin.md",
            "integrations/develocity.md",
            "integrations/mcp.md",
        ).forEach { required ->
            assertTrue(indexMd.contains(required), "index.md should include: $required")
        }
        assertFalse(indexMd.contains("feature-kicker"))
        assertFalse(indexMd.contains("Needs JDK 21"))
        assertFalse(indexMd.contains("Historical analysis and observation sessions"))
        assertFalse(indexMd.contains("daemonitor-cli observe --"))
    }

    @Test
    fun `cli reference stays synchronized with native command source`() {
        val nativeCommands = listOf(
            "top",
            "ps",
            "history",
            "builds",
            "logs",
            "health",
            "metrics",
            "events",
            "host",
            "export",
            "observe",
            "sessions",
        )
        val nativeOptions = listOf(
            "--socket",
            "--poll-interval",
            "--no-color",
            "--no-autostart",
            "--json",
            "--details",
            "--format",
            "--output",
            "--since",
            "--limit",
            "--pid",
            "--project",
            "--status",
            "--ecosystem",
            "--include-logs",
            "--include-project-path",
            "--watch",
            "--until",
            "--fail-on-rss",
            "--help",
            "--version",
        )

        nativeCommands.forEach { cmd ->
            assertTrue(
                cliReferenceMd.contains("`daemonitor-cli $cmd"),
                "reference/cli-commands.md should document command: $cmd",
            )
            assertTrue(
                nativeCommandSource.contains("\"$cmd\""),
                "command.go should define native command: $cmd",
            )
        }
        nativeOptions.forEach { opt ->
            assertTrue(
                cliReferenceMd.contains("`$opt"),
                "reference/cli-commands.md should document option: $opt",
            )
            assertTrue(
                nativeCommandSource.contains(opt),
                "command.go should define native option: $opt",
            )
        }
        assertTrue(nativeCommandSource.contains("NO_COLOR"))
    }

    @Test
    fun `process types and mcp tools are documented`() {
        listOf(
            "`GRADLE_DAEMON`",
            "`GRADLE_WRAPPER`",
            "`KOTLIN_DAEMON`",
            "`KOTLIN_TOOLCHAIN`",
            "`TEST_WORKER`",
            "`GRADLE_WORKER`",
            "`UNKNOWN_GRADLE_WORKER`",
            "`JAVA_GRADLE_RELATED`",
            "`XCODE_BUILD`",
            "`XCODE_BUILD_SERVICE`",
            "`XCODE_COMPILER`",
            "`XCODE_TOOL`",
        ).forEach { procType ->
            assertTrue(
                processTypesMd.contains(procType),
                "reference/process-types.md should document $procType",
            )
        }

        listOf(
            "`daemonitor_current_processes`",
            "`daemonitor_builds_for_process`",
            "`daemonitor_search_history`",
        ).forEach { tool ->
            assertTrue(mcpMd.contains(tool), "integrations/mcp.md should document $tool")
        }
    }

    @Test
    fun `documentation avoids hardcoded installer versions and third-party trackers`() {
        val versionPattern = Regex("""Daemonitor-\d+\.\d+\.\d+""")
        val forbiddenTrackers = listOf(
            "googletagmanager",
            "google-analytics",
            "gtag(",
            "analytics.js",
            "plausible.io",
            "segment.com",
            "hotjar",
            "facebook.net",
        )

        Files.walk(contentRoot).use { stream ->
            stream.filter { Files.isRegularFile(it) && (it.toString().endsWith(".md") || it.toString().endsWith(".html") || it.toString().endsWith(".js")) }
                .forEach { file ->
                    val text = Files.readString(file)
                    assertFalse(
                        versionPattern.containsMatchIn(text),
                        "$file must not hardcode a Daemonitor installer version",
                    )
                    forbiddenTrackers.forEach { tracker ->
                        assertFalse(
                            text.lowercase().contains(tracker),
                            "$file must not include tracker reference: $tracker",
                        )
                    }
                }
        }

        assertTrue(
            installationMd.contains("https://github.com/cdsap/daemonitor/releases/latest"),
            "Installation guide should link to latest GitHub Releases",
        )
    }

    @Test
    fun `legacy URL compatibility redirects are preserved`() {
        assertTrue(cliCompatHtml.contains("reference/cli-commands/"))
        listOf("#download", "#cli", "#gradle-plugin", "#mcp", "#privacy", "#features", "#surfaces").forEach { frag ->
            assertTrue(
                legacyRedirectsJs.contains("\"$frag\""),
                "legacy-redirects.js should preserve fragment: $frag",
            )
        }
    }

    @Test
    fun `documentation workflow builds with zensical and replaces legacy pages workflow`() {
        assertFalse(
            Files.exists(Path.of(".github/workflows/pages.yml")),
            "Legacy .github/workflows/pages.yml should be removed to avoid competing deployments",
        )
        assertFalse(
            Files.exists(Path.of("site")),
            "Legacy site/ directory should be removed after migration",
        )

        listOf(
            "name: Documentation",
            "pull_request:",
            "branches: [main]",
            "workflow_dispatch:",
            "astral-sh/setup-uv@d4b2f3b6ecc6e67c4457f6d3e41ec42d3d0fcb86",
            "uv sync --locked --directory website",
            "uv run --directory website zensical build --clean",
            "python3 website/scripts/validate_docs.py --check-build",
            "actions/upload-pages-artifact@56afc609e74202658d3ffba0e8f6dda462b719fa",
            "path: website/build",
            "actions/deploy-pages@d6db90164ac5ed86f2b6aed7e0febac5b3c0c03e",
            "name: github-pages",
        ).forEach { required ->
            assertTrue(docsWorkflow.contains(required), "documentation.yml should include: $required")
        }
    }

    @Test
    fun `README links to the public documentation website`() {
        assertTrue(
            readme.contains("https://cdsap.github.io/daemonitor/"),
            "README should link to the GitHub Pages documentation site",
        )
        assertTrue(
            readme.contains("https://cdsap.github.io/daemonitor/reference/cli-commands/"),
            "README should link to the new CLI reference path",
        )
    }
}
