package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.application.MonitoringMode
import io.github.cdsap.daemonitor.distribution.DistributionChannel
import io.github.cdsap.daemonitor.platform.AppDirectories
import java.nio.file.Files
import java.nio.file.Path
import java.sql.DriverManager
import java.util.concurrent.TimeUnit
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Assumptions.assumeTrue

/** Opt-in real helper test; see docs/mac-app-store-storage.md for sandbox execution. */
class ContainerCoreIntegrationTest {
    @Test
    fun `container handshake snapshot persistence stale recovery and restart`() {
        val binary = System.getenv("DAEMONITOR_TEST_CORED")?.let(Path::of)
        assumeTrue(binary != null, "set DAEMONITOR_TEST_CORED to a built cored binary")
        assumeTrue(System.getProperty("os.name").lowercase().contains("mac"))
        // /tmp keeps the full container layout below Darwin's sockaddr_un limit.
        val home = Files.createTempDirectory(Path.of("/tmp"), "dm-")
        val dirs = AppDirectories.discover(
            home = home.toString(), osName = "Mac OS X", getenv = { null },
            distribution = DistributionChannel.APP_STORE,
        )
        val direct = AppDirectories.discover(home = home.toString(), osName = "Mac OS X", getenv = { null })
        var process: Process? = null
        try {
            fun launch(): GoCoreResolveResult = resolveGoCore(
                GoCorePreference.PreferGo, dirs.databasePath,
                defaultDatabase = dirs.databasePath, defaultSocket = dirs.coreSocketPath,
                findBinary = { binary },
                startCore = { executable, socket, db, days ->
                    val args = listOf(
                        executable.toAbsolutePath().toString(), "-socket", socket.toString(),
                        "-db", db.toString(), "-retention", "${days * 24}h",
                        "-gradle-user-home", dirs.gradleUserHome.toString(),
                    )
                    val profile = System.getenv("DAEMONITOR_TEST_SANDBOX_PROFILE")
                    val command = if (profile == null) args else listOf(
                        "/usr/bin/sandbox-exec", "-D", "CONTAINER=${home.toRealPath()}", "-f", profile,
                    ) + args
                    process = ProcessBuilder(command).redirectError(ProcessBuilder.Redirect.INHERIT)
                        .redirectOutput(ProcessBuilder.Redirect.DISCARD).start()
                    true
                },
                waitHealthyMs = 15_000,
            )
            fun health() = GoCoreSnapshotParser.parseHealth(unixHttpGet(dirs.coreSocketPath, "/v1/health"))
            val first = launch()
            assertTrue(first.startedCore)
            assertEquals(MonitoringMode.SharedCoreOwnedPersistence, first.wiring.mode)
            assertNotNull(first.wiring.processSource).currentProcesses()
            val before = health()
            assertEquals(dirs.databasePath.toString(), before.databasePath)
            assertNotNull(before.identity)
            // Write a sentinel with the Kotlin SQLite driver and verify it survives a killed core.
            DriverManager.getConnection("jdbc:sqlite:${dirs.databasePath}").use { db ->
                db.createStatement().use {
                    it.execute("CREATE TABLE container_regression (value TEXT NOT NULL)")
                    it.execute("INSERT INTO container_regression VALUES ('persisted')")
                }
            }
            process!!.destroyForcibly()
            assertTrue(process.waitFor(10, TimeUnit.SECONDS))
            assertTrue(Files.exists(dirs.coreSocketPath), "SIGKILL leaves a stale endpoint")
            val second = launch()
            assertTrue(second.startedCore)
            assertEquals(MonitoringMode.SharedCoreOwnedPersistence, second.wiring.mode)
            assertNotNull(second.wiring.processSource).currentProcesses()
            val after = health()
            assertEquals(before.storageId, after.storageId)
            assertNotEquals(before.coreInstanceId, after.coreInstanceId)
            DriverManager.getConnection("jdbc:sqlite:${dirs.databasePath}").use { db ->
                db.createStatement().use { statement ->
                    statement.executeQuery("SELECT value FROM container_regression").use {
                        assertTrue(it.next())
                        assertEquals("persisted", it.getString(1))
                    }
                }
            }
            assertFalse(Files.exists(direct.appSupportDir), "DIRECT data stays untouched")
            assertEquals("rwx------", java.nio.file.attribute.PosixFilePermissions.toString(
                Files.getPosixFilePermissions(dirs.coreSocketPath.parent),
            ))
        } finally {
            process?.let { it.destroy(); if (!it.waitFor(10, TimeUnit.SECONDS)) { it.destroyForcibly(); it.waitFor() } }
            Files.walk(home).use { paths -> paths.sorted(Comparator.reverseOrder()).forEach(Files::deleteIfExists) }
        }
    }
}
