package io.github.cdsap.daemonitor.docs

import java.nio.file.Files
import java.nio.file.Path
import org.junit.jupiter.api.condition.EnabledOnOs
import org.junit.jupiter.api.condition.OS
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class MacAppStoreReleaseTest {
    @Test
    @EnabledOnOs(OS.LINUX, OS.MAC)
    fun `store verifier rejects invalid profiles entitlements versions and installers`() {
        val process = ProcessBuilder("python3", "-B", "scripts/test_mac_app_store.py")
            .redirectErrorStream(true)
            .start()
        val output = process.inputStream.bufferedReader().readText()
        assertEquals(0, process.waitFor(), output)
    }

    @Test
    fun `store release is manual protected and does not export signing material`() {
        val workflow = Files.readString(Path.of(".github/workflows/mac-app-store.yml"))
        assertTrue(workflow.contains("workflow_dispatch:"))
        assertFalse(workflow.contains("push:"))
        assertFalse(workflow.contains("pull_request"))
        assertTrue(workflow.contains("if: github.ref == 'refs/heads/main'"))
        assertTrue(workflow.contains("inputs.authorize_upload && 'mac-app-store-upload' || 'mac-app-store-validation'"))
        assertTrue(workflow.contains("default: false"))
        assertTrue(workflow.contains("persist-credentials: false"))
        assertTrue(workflow.contains("if: always()"))
        assertFalse(workflow.contains("uses: actions/upload-artifact"))
        assertFalse(workflow.contains("uses: actions/cache"))
        val script = Files.readString(Path.of("scripts/mac-app-store-release.sh"))
        assertTrue(script.indexOf("--validate-app") < script.indexOf("--upload-app"))
        assertTrue(script.contains("if [[ \"\${STORE_AUTHORIZE_UPLOAD:-false}\" == true ]]"))
        assertTrue(script.contains("trap cleanup EXIT"))
        assertFalse(script.contains("set -x"))
    }
}
