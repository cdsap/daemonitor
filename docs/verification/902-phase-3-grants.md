# Phase 3 · Read-only JVM folder access

Run on a Mac with Command Line Tools from the repository root.

```sh
/usr/bin/python3 scripts/grant-spike/check.py "$JDK21" "$JDK17" "$JDK25"
```

Choose only the current user's hsperfdata directory shown in the panel. Cancel to stop. The folder may contain sensitive JVM arguments. The ad hoc signed reader uses the Store entitlement file, opens only the test PID relative to the selected directory and checks owner, device and inode before parsing. It never lists the directory. The unsandboxed harness supplies fixture identities and reference measurements. Production process matching needs separate validation.

The first reader creates a read-only security-scoped bookmark in sandbox temporary storage. Each subsequent sample launches a fresh reader with UI disabled during restore. Later JVMs create new files after the initial grant. Each row prints JDK, access mode, measured heap bytes and reference bytes. The last test deletes the bookmark and expects exit 6 (no bookmark) in a fresh reader while the last JVM is still alive. Cleanup also runs on normal cancellation or error.

This tests short-lived process restarts only. Temporary storage does not establish persistence across a reboot, application update, or folder recreation. For production, store the bookmark in application support, stop access on disconnect, and offer reconnection for stale or revoked grants. Validate again with a signed installed app and real workloads.

On December 17, 2026 the initial picker timed out after 240 seconds before selection. Cleanup completed. The multi-JDK restore test remains pending.
