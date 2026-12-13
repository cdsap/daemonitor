package io.github.cdsap.daemonitor.coreipc

import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.nio.file.Files
import java.util.concurrent.TimeUnit
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class StoreCoreBootstrapTest {
    @Test
    fun `Store binds only a Store helper and retains ownership until Quit`() {
        for (channel in listOf("DIRECT", "APP_STORE")) {
            val root = Files.createTempDirectory("store-core")
            try {
                Files.createFile(Files.createDirectories(root.resolve("Contents/MacOS")).resolve("daemonitor-cored")).toFile().setExecutable(true)
                val process = FakeHelper()
                val resolve = {
                    resolveOwnedStoreCore(root.resolve("db"), root.resolve("default.sock"), 15,
                        resourcesDirectory = root.resolve("Contents/app/resources").toString(), waitHealthyMs = 0,
                        fetch = { _, path ->
                            assertEquals("/v1/health", path)
                            """{"status":"ok","pid":42,"distribution":"$channel","host_id":"h","core_instance_id":"i","storage_id":"s"}"""
                        },
                        start = { binary, socket, _, _ ->
                            assertEquals(Files.createDirectories(root.resolve("Contents/MacOS")).resolve("daemonitor-cored"), binary)
                            assertFalse(socket == root.resolve("default.sock"))
                            Files.createFile(socket)
                            process
                        },
                    )
                }
                if (channel == "DIRECT") {
                    assertFailsWith<IllegalStateException> { resolve() }
                    assertFalse(process.isAlive)
                } else {
                    val result = resolve()
                    assertTrue(process.isAlive)
                    assertTrue(result.startedCore)
                    assertTrue(result.wiring.processSource != null)
                    result.close()
                    assertFalse(process.isAlive)
                }
            } finally { root.toFile().deleteRecursively() }
        }
    }

    @Test
    fun `Store requires bundled binary and never starts a PATH fallback`() {
        val root = Files.createTempDirectory("store-core")
        try {
            assertFailsWith<IllegalStateException> {
                resolveOwnedStoreCore(root.resolve("db"), root.resolve("core.sock"), 15,
                    fetch = { _, _ -> error("must not connect") }, waitHealthyMs = 0,
                    resourcesDirectory = root.resolve("Contents/app/resources").toString(),
                    start = { _, _, _, _ -> error("must not start") },
                )
            }
        } finally { root.toFile().deleteRecursively() }
    }

    @Test
    fun `Quit closes only owned helper and removes its socket even after repeated close`() {
        val root = Files.createTempDirectory("store-core")
        try {
            val socket = Files.createFile(root.resolve("store.sock"))
            val process = FakeHelper()
            val helper = OwnedStoreHelper(process, socket)
            helper.close()
            helper.close()
            assertFalse(process.isAlive)
            assertTrue(process.forced)
            assertFalse(Files.exists(socket))
        } finally { root.toFile().deleteRecursively() }
    }

    @Test
    fun `failed startup stops helper instead of using JVM fallback`() {
        val root = Files.createTempDirectory("store-core")
        try {
            val binary = Files.createFile(Files.createDirectories(root.resolve("Contents/MacOS")).resolve("daemonitor-cored"))
            binary.toFile().setExecutable(true)
            val process = FakeHelper()
            assertFailsWith<IllegalStateException> {
                resolveOwnedStoreCore(root.resolve("db"), root.resolve("core.sock"), 15,
                    fetch = { _, _ -> error("not ready") }, waitHealthyMs = 0,
                    resourcesDirectory = root.resolve("Contents/app/resources").toString(), start = { _, _, _, _ -> process },
                )
            }
            assertFalse(process.isAlive)
        } finally { root.toFile().deleteRecursively() }
    }

    @Test
    fun `Store diagnostic reason crosses IPC without invented measurements`() {
        val row = GoCoreSnapshotParser.parseProcesses("""{"processes":[{
            "pid":42,"type":"GRADLE_DAEMON","rss_memory_mb":512,"cpu_percent":12.0,
            "heap_available":false,"heap_used_mb":null,"heap_sampled_at_ms":null,
            "heap_probe_diagnostics":[{"category":"app_store_read_only"}]
        }]}""").single()
        assertEquals(512L, row.rssMemoryMb)
        assertEquals(12.0, row.cpuPercent)
        assertFalse(row.liveHeap!!.available)
        assertNull(row.liveHeap!!.usedMb)
        assertEquals(CapabilityPolicy.UNAVAILABLE_REASON,
            io.github.cdsap.daemonitor.domain.LiveMetricLabels.liveHeapUsedDetail(row))
    }

    private class FakeHelper : Process() {
        private var alive = true
        override fun pid() = 42L
        var forced = false
        override fun getOutputStream() = ByteArrayOutputStream()
        override fun getInputStream() = ByteArrayInputStream(byteArrayOf())
        override fun getErrorStream() = ByteArrayInputStream(byteArrayOf())
        override fun waitFor(): Int { alive = false; return 0 }
        override fun waitFor(timeout: Long, unit: TimeUnit): Boolean = !alive
        override fun exitValue(): Int = if (alive) throw IllegalThreadStateException() else 0
        override fun isAlive() = alive
        override fun destroy() {}
        override fun destroyForcibly(): Process { alive = false; forced = true; return this }
    }
}
