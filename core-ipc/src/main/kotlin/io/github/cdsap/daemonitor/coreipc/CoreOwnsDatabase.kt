package io.github.cdsap.daemonitor.coreipc

import java.nio.file.Files
import java.nio.file.Path
import java.sql.DriverManager

/** Locality is supplied by the connection owner, never inferred from a socket or host label. */
enum class CoreTransport { LOCAL, SSH, UNKNOWN }

/** Only the configured local file is probed. Never open a path supplied by the peer. */
internal fun coreOwnsDatabase(
    localDatabase: Path,
    transport: CoreTransport,
    health: GoCoreHealthSnapshot?,
): Boolean {
    if (transport != CoreTransport.LOCAL || health?.identity == null || !Files.isRegularFile(localDatabase)) return false
    return runCatching {
        Class.forName("org.sqlite.JDBC")
        val uri = localDatabase.toAbsolutePath().toUri().toASCIIString()
        DriverManager.getConnection("jdbc:sqlite:$uri?mode=ro").use { db ->
            db.createStatement().use { statement ->
                statement.executeQuery("SELECT host_id, core_instance_id, storage_id FROM core_storage_identity WHERE singleton=1").use { row ->
                    row.next() && CoreIdentity(row.getString(1), row.getString(2), row.getString(3)) == health.identity
                }
            }
        }
    }.getOrDefault(false)
}
