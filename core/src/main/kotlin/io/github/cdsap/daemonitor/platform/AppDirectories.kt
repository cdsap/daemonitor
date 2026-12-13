package io.github.cdsap.daemonitor.platform

import io.github.cdsap.daemonitor.BuildInfo
import io.github.cdsap.daemonitor.distribution.DistributionChannel
import java.nio.file.Path
import kotlin.io.path.Path

/**
 * Platform application directories — database, settings, and Gradle user home.
 * Path discovery stays at the infrastructure/platform edge; application policy does not live here.
 */
data class AppDirectories(
    val databasePath: Path,
    val settingsPath: Path,
    val gradleUserHome: Path,
    val appSupportDir: Path,
    val coreSocketPath: Path = appSupportDir.resolve("daemonitor-core.sock"),
) {
    /** Staging directory for downloaded / extracted update artifacts. */
    val updatesDirectory: Path get() = appSupportDir.resolve("updates")

    companion object {
        /** Process-wide directories discovered from the current environment. */
        val system: AppDirectories by lazy { discover(distribution = BuildInfo.current.distribution) }

        /**
         * Resolve per-user application-data and Gradle paths from [home], [osName], and [getenv].
         * Injectable for tests; production callers use [system].
         *
         * DIRECT platform conventions (unchanged):
         *   - Windows: `%LOCALAPPDATA%\Daemonitor` (fallback `~/AppData/Local`)
         *   - macOS:   `~/Library/Application Support/Daemonitor`
         *   - Linux/other: `$XDG_DATA_HOME/Daemonitor` (fallback `~/.local/share`)
         * APP_STORE uses this bundle's macOS container Data directory, with `.ipc/c.sock`
         * for IPC. It fails before launch when the container endpoint cannot fit sockaddr_un.
         */
        fun discover(
            home: String = System.getProperty("user.home"),
            osName: String = System.getProperty("os.name"),
            getenv: (String) -> String? = System::getenv,
            distribution: DistributionChannel = DistributionChannel.DIRECT,
        ): AppDirectories {
            val appStore = distribution == DistributionChannel.APP_STORE
            require(!appStore || osName.lowercase().let { it.contains("mac") || it.contains("darwin") }) {
                "APP_STORE storage requires macOS"
            }
            // user.home can remain the real home in a JVM launched by a sandboxed native host.
            // Prefer HOME only when it names this bundle's container, never a DIRECT data directory.
            val suffix = Path("Library/Containers/io.github.cdsap.daemonitor/Data")
            val container = if (appStore) {
                listOfNotNull(getenv("HOME")?.let { Path(it) }, Path(home))
                    .firstOrNull { it.isAbsolute && it.endsWith(suffix) }
                    ?: Path(home).resolve(suffix)
            } else null
            val appSupportDir = resolveAppSupportDir(container?.toString() ?: home, osName, getenv)
            val socket = container?.resolve(".ipc/c.sock") ?: appSupportDir.resolve("daemonitor-core.sock")
            if (appStore) validateCoreSocketPath(socket, osName)
            return AppDirectories(
                databasePath = appSupportDir.resolve("watcher.db"),
                settingsPath = appSupportDir.resolve("settings.properties"),
                gradleUserHome = (container ?: Path(home)).resolve(".gradle"),
                appSupportDir = appSupportDir,
                coreSocketPath = socket,
            )
        }

        private fun resolveAppSupportDir(
            home: String,
            osName: String,
            getenv: (String) -> String?,
        ): Path {
            val normalized = osName.lowercase()
            return when {
                normalized.startsWith("windows") -> {
                    val localAppData = getenv("LOCALAPPDATA")
                    if (!localAppData.isNullOrBlank()) Path(localAppData, "Daemonitor")
                    else Path(home, "AppData", "Local", "Daemonitor")
                }
                normalized.contains("mac") || normalized.contains("darwin") ->
                    Path(home, "Library", "Application Support", "Daemonitor")
                else -> {
                    val xdg = getenv("XDG_DATA_HOME")
                    if (!xdg.isNullOrBlank()) Path(xdg, "Daemonitor")
                    else Path(home, ".local", "share", "Daemonitor")
                }
            }
        }
    }
}

/** Check the encoded sockaddr_un path, including its terminating NUL, before launching a helper. */
fun validateCoreSocketPath(path: Path, osName: String = System.getProperty("os.name")) {
    val os = osName.lowercase()
    if (os.startsWith("windows")) return
    val limit = if (os.contains("mac") || os.contains("darwin")) 104 else 108
    val bytes = path.toAbsolutePath().toString().toByteArray(Charsets.UTF_8).size + 1
    require(bytes <= limit) {
        "Core socket path requires $bytes UTF-8 bytes including terminator; limit is $limit. " +
            "Use a shorter private socket path (-socket / --core-socket), or a shorter home/container path for APP_STORE."
    }
}
