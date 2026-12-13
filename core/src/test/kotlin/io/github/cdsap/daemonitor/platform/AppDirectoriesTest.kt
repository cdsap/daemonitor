package io.github.cdsap.daemonitor.platform

import io.github.cdsap.daemonitor.distribution.DistributionChannel
import kotlin.io.path.Path
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class AppDirectoriesTest {

    @Test
    fun `app store uses isolated container storage and a short private endpoint`() {
        val absoluteHome = Path("/Users/ada").toAbsolutePath().toString()
        val dirs = AppDirectories.discover(
            home = absoluteHome, osName = "Mac OS X", getenv = { null },
            distribution = DistributionChannel.APP_STORE,
        )
        val container = Path(absoluteHome).resolve("Library/Containers/io.github.cdsap.daemonitor/Data")
        assertEquals(container.resolve("Library/Application Support/Daemonitor/watcher.db"), dirs.databasePath)
        assertEquals(container.resolve("Library/Application Support/Daemonitor/settings.properties"), dirs.settingsPath)
        assertEquals(container.resolve(".ipc/c.sock"), dirs.coreSocketPath)
        assertTrue(dirs.coreSocketPath.toString().toByteArray(Charsets.UTF_8).size + 1 <= 104)
        // A sandboxed JVM may already report the container as user.home or HOME.
        for (home in listOf(absoluteHome, container.toString())) {
            for (nativeHome in listOf(null, container.toString())) {
                assertEquals(dirs, AppDirectories.discover(
                    home = home, osName = "Darwin", getenv = { if (it == "HOME") nativeHome else null },
                    distribution = DistributionChannel.APP_STORE,
                ))
            }
        }
    }

    @Test
    fun `short non-ASCII home is supported and DIRECT ignores container HOME`() {
        val home = Path("/Users/李").toAbsolutePath().toString()
        val container = "$home/Library/Containers/io.github.cdsap.daemonitor/Data"
        val store = AppDirectories.discover(home, "Mac OS X", { null }, DistributionChannel.APP_STORE)
        assertEquals(Path("$container/.ipc/c.sock"), store.coreSocketPath)
        val direct = AppDirectories.discover(home, "Mac OS X", { container })
        assertEquals(Path("$home/Library/Application Support/Daemonitor/watcher.db"), direct.databasePath)
        assertEquals(Path("$home/Library/Application Support/Daemonitor/daemonitor-core.sock"), direct.coreSocketPath)
    }

    @Test
    fun `long and multibyte container paths fail with an actionable byte limit error`() {
        for (name in listOf("a".repeat(70), "界".repeat(20))) {
            val error = assertFailsWith<IllegalArgumentException> {
                AppDirectories.discover(
                    home = "/Users/$name", osName = "Mac OS X", getenv = { null },
                    distribution = DistributionChannel.APP_STORE,
                )
            }
            assertTrue(error.message!!.contains("UTF-8"))
            assertTrue(error.message!!.contains("shorter"))
        }
    }

    @Test
    fun `Darwin endpoint limit includes the null terminator and UTF-8 bytes`() {
        val root = Path("/").toAbsolutePath().toString()
        val remaining = 103 - root.toByteArray(Charsets.UTF_8).size
        validateCoreSocketPath(Path(root + "a".repeat(remaining)), "Mac OS X")
        assertFailsWith<IllegalArgumentException> {
            validateCoreSocketPath(Path(root + "a".repeat(remaining + 1)), "Darwin")
        }
        assertFailsWith<IllegalArgumentException> {
            validateCoreSocketPath(Path("/" + "界".repeat(35)), "Mac OS X")
        }
    }

    @Test
    fun `discovers macOS application support paths`() {
        val dirs = AppDirectories.discover(
            home = "/Users/ada",
            osName = "Mac OS X",
            getenv = { null },
        )
        assertEquals(Path("/Users/ada/Library/Application Support/Daemonitor"), dirs.appSupportDir)
        assertEquals(Path("/Users/ada/Library/Application Support/Daemonitor/watcher.db"), dirs.databasePath)
        assertEquals(
            Path("/Users/ada/Library/Application Support/Daemonitor/settings.properties"),
            dirs.settingsPath,
        )
        assertEquals(Path("/Users/ada/.gradle"), dirs.gradleUserHome)
        assertEquals(Path("/Users/ada/Library/Application Support/Daemonitor/updates"), dirs.updatesDirectory)
        assertEquals(
            Path("/Users/ada/Library/Application Support/Daemonitor/daemonitor-core.sock"),
            dirs.coreSocketPath,
        )
    }

    @Test
    fun `discovers Windows LOCALAPPDATA when set`() {
        val dirs = AppDirectories.discover(
            home = "C:\\Users\\ada",
            osName = "Windows 11",
            getenv = { key -> if (key == "LOCALAPPDATA") "D:\\LocalAppData" else null },
        )
        assertEquals(Path("D:\\LocalAppData", "Daemonitor"), dirs.appSupportDir)
        assertEquals(Path("D:\\LocalAppData", "Daemonitor", "watcher.db"), dirs.databasePath)
        assertEquals(Path("C:\\Users\\ada", ".gradle"), dirs.gradleUserHome)
    }

    @Test
    fun `falls back to AppData Local on Windows without LOCALAPPDATA`() {
        val dirs = AppDirectories.discover(
            home = "C:\\Users\\ada",
            osName = "Windows 11",
            getenv = { null },
        )
        assertEquals(Path("C:\\Users\\ada", "AppData", "Local", "Daemonitor"), dirs.appSupportDir)
    }

    @Test
    fun `discovers Linux XDG_DATA_HOME when set`() {
        val dirs = AppDirectories.discover(
            home = "/home/ada",
            osName = "Linux",
            getenv = { key -> if (key == "XDG_DATA_HOME") "/var/data" else null },
        )
        assertEquals(Path("/var/data/Daemonitor"), dirs.appSupportDir)
        assertEquals(Path("/home/ada/.gradle"), dirs.gradleUserHome)
    }

    @Test
    fun `falls back to local share on Linux without XDG_DATA_HOME`() {
        val dirs = AppDirectories.discover(
            home = "/home/ada",
            osName = "Linux",
            getenv = { null },
        )
        assertEquals(Path("/home/ada/.local/share/Daemonitor"), dirs.appSupportDir)
    }
}
