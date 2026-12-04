package io.github.cdsap.daemonitor.coreipc

import java.nio.file.Files
import java.sql.DriverManager
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue
import kotlin.test.assertFailsWith
import io.github.cdsap.daemonitor.application.MonitoringMode

class CoreOwnsDatabaseTest {
    @Test
    fun `only explicit local transport with matching live storage proof permits shared reads`() {
        val dir = Files.createTempDirectory("core-storage")
        val db = dir.resolve("core.db")
        Class.forName("org.sqlite.JDBC")
        try {
            DriverManager.getConnection("jdbc:sqlite:$db").use { connection ->
                connection.createStatement().use {
                    it.execute("CREATE TABLE core_storage_identity(singleton INTEGER, host_id TEXT, core_instance_id TEXT, storage_id TEXT)")
                    it.execute("INSERT INTO core_storage_identity VALUES (1, 'host', 'instance', 'storage')")
                }
            }
            val health = GoCoreHealthSnapshot(db.toString(), null, null, "host", "instance", "storage")
            assertTrue(coreOwnsDatabase(db, CoreTransport.LOCAL, health))
            assertFalse(coreOwnsDatabase(db, CoreTransport.SSH, health))
            assertFalse(coreOwnsDatabase(db, CoreTransport.UNKNOWN, health))
            assertFalse(coreOwnsDatabase(db, CoreTransport.LOCAL, health.copy(coreInstanceId = "restarted")))
            assertFalse(coreOwnsDatabase(db, CoreTransport.LOCAL, health.copy(storageId = "other-storage")))
            assertFalse(coreOwnsDatabase(db, CoreTransport.LOCAL, health.copy(hostId = "other-host")))
            assertFalse(coreOwnsDatabase(db, CoreTransport.LOCAL, health.copy(storageId = null)))
            assertFalse(coreOwnsDatabase(db, CoreTransport.LOCAL, null))
            val socket = dir.resolve("core.sock")
            Files.createFile(socket)
            val wiring = wireGoCore(socket, db, transport = CoreTransport.LOCAL, fetch = { _, path ->
                if (path == "/v1/health") """{"host_id":"host","core_instance_id":"instance","storage_id":"storage"}""" else "{}"
            })
            assertTrue(wiring.mode is MonitoringMode.SharedCoreOwnedPersistence)
            wiring.processSource!!.currentProcesses()
            // Replacing the storage proof invalidates even a peer still reporting the old identity.
            DriverManager.getConnection("jdbc:sqlite:$db").use { connection ->
                connection.createStatement().use { it.execute("UPDATE core_storage_identity SET core_instance_id='replacement'") }
            }
            assertFailsWith<GoCoreUnavailableException> { wiring.processSource.currentProcesses() }
            Files.delete(socket)
            val missing = dir.resolve("missing.db")
            assertFalse(coreOwnsDatabase(missing, CoreTransport.LOCAL, health))
            assertFalse(Files.exists(missing))
        } finally {
            Files.deleteIfExists(db)
            Files.deleteIfExists(dir)
        }
    }
}
