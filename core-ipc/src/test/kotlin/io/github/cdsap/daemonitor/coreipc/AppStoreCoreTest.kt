package io.github.cdsap.daemonitor.coreipc

import org.junit.jupiter.api.condition.EnabledOnOs
import org.junit.jupiter.api.condition.OS
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@EnabledOnOs(OS.MAC, OS.LINUX)
class AppStoreCoreTest {
    @Test
    fun `installed helper lookup requires the nested executable even if resources contain a binary`() {
        val root = Files.createTempDirectory("app-store-bundle")
        try {
            val resources = Files.createDirectories(root.resolve("Daemonitor.app/Contents/app/resources"))
            Files.writeString(resources.resolve("daemonitor-cored"), "resource").toFile().setExecutable(true)
            assertNull(findAppStoreCoredBinary(resources.toString()))
            val helper = resources.parent.parent.resolve("MacOS/daemonitor-cored")
            Files.createDirectories(helper.parent)
            Files.writeString(helper, "nested").toFile().setExecutable(true)
            assertEquals(helper, findAppStoreCoredBinary(resources.toString()))
            helper.toFile().setExecutable(false, false)
            assertNull(findAppStoreCoredBinary(resources.toString()))
            assertNull(findAppStoreCoredBinary(null))
            assertNull(findAppStoreCoredBinary(root.toString()))
            // Linux temporary directories often have only two components below the filesystem root.
            assertNull(findAppStoreCoredBinary(root.root.resolve("tmp/bundle").toString()))
        } finally {
            root.toFile().deleteRecursively()
        }
    }

    @Test
    fun `missing helper fails without selecting a JVM collector`() {
        val directory = Files.createTempDirectory("missing-helper")
        try {
            assertFailsWith<GoCoreUnavailableException> {
                launchAppStoreCore(directory.resolve("watcher.db"), findBinary = { null }, start = { _, _, _, _ -> error("unexpected start") })
            }
        } finally {
            directory.toFile().deleteRecursively()
        }
    }

    @Test
    fun `exec permission failure is reported without fallback`() {
        val directory = Files.createTempDirectory("denied-helper")
        try {
            val failure = assertFailsWith<GoCoreUnavailableException> {
                launchAppStoreCore(
                    directory.resolve("watcher.db"), socket = directory.resolve("core.sock"),
                    findBinary = { directory.resolve("daemonitor-cored") },
                    start = { _, _, _, _ -> throw java.io.IOException("Permission denied") },
                )
            }
            assertTrue(failure.message!!.contains("Permission denied"))
        } finally {
            directory.toFile().deleteRecursively()
        }
    }

    @Test
    fun `owned child is stopped on close and can be launched again`() {
        val dir = Files.createTempDirectory("owned-core")
        try {
            repeat(2) {
                val process = ProcessBuilder("/bin/sleep", "60").start()
                val socket = dir.resolve("core.sock")
                Files.deleteIfExists(socket)
                Files.createFile(socket)
                try {
                    val result = launchAppStoreCore(
                        dir.resolve("watcher.db"), socket = socket,
                        findBinary = { dir.resolve("daemonitor-cored") },
                        start = { _, _, _, _ -> process },
                        fetch = { _, _ -> """{"status":"ok","distribution":"APP_STORE","pid":${process.pid()}}""" },
                        waitHealthyMs = 0,
                    )
                    result.close()
                    result.close()
                    assertFalse(process.isAlive)
                } finally {
                    process.destroyForcibly()
                    process.waitFor()
                }
            }
        } finally {
            dir.toFile().deleteRecursively()
        }
    }

    @Test
    fun `failed launch and unrelated health both stop the owned child and fail closed`() {
        val dir = Files.createTempDirectory("failed-core")
        try {
            for (health in listOf("denied", """{"status":"ok","distribution":"APP_STORE","pid":1}""")) {
                val process = ProcessBuilder("/bin/sleep", "60").start()
                val socket = dir.resolve("core.sock")
                if (!Files.exists(socket)) Files.createFile(socket)
                try {
                    assertFailsWith<GoCoreUnavailableException> {
                        launchAppStoreCore(
                            dir.resolve("watcher.db"), socket = socket,
                            findBinary = { dir.resolve("daemonitor-cored") },
                            start = { _, _, _, _ -> process },
                            fetch = { _, _ -> health },
                            waitHealthyMs = 0,
                        )
                    }
                    assertFalse(process.isAlive)
                } finally {
                    process.destroyForcibly()
                    process.waitFor()
                }
            }
        } finally {
            dir.toFile().deleteRecursively()
        }
    }
}
