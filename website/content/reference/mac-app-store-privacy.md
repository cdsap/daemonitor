# Daemonitor privacy policy for the Mac App Store edition

Last updated December 19, 2026. This policy applies to the Mac App Store edition of Daemonitor by Iñaki Villar Algaba.

Daemonitor monitors builds locally on your Mac. It processes information such as process names and identifiers, resource usage, project paths and command lines. No account is required. The app does not send monitoring data to the developer or advertisers or use it for tracking.

## Optional access

If you connect Gradle logs, Daemonitor reads them to display build details and save history. If you connect JVM performance files, it reads counters to estimate memory use and show garbage collection activity. These sources can contain command-line arguments, paths and secrets. Redaction is best effort. Avoid putting secrets in build arguments.

## Storage and control

Daemonitor stores settings, folder permissions and history locally. In Settings → Data Sources, disconnect either folder to stop new reads from it and remove the saved grant. Live process monitoring can continue. Disconnecting does not erase history. Use the retention setting to limit saved history. To erase the local database, quit Daemonitor and move watcher.db and its associated watcher.db-wal and watcher.db-shm files, if present, from the folder below to Trash. Empty Trash to permanently remove those copies. This removes all saved database history.

`~/Library/Containers/io.github.cdsap.daemonitor/Data/Library/Application Support/Daemonitor/`

## Support

Information you choose to post on GitHub is public and subject to GitHub’s privacy policy. Do not post raw logs, credentials or sensitive screenshots.

For privacy questions, [contact the maintainer](https://github.com/cdsap/daemonitor/issues/new) with a general description only. Do not include personal information. See also [Mac App Store support](mac-app-store-support.md).
