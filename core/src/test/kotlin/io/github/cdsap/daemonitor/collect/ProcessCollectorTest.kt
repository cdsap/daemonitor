package io.github.cdsap.daemonitor.collect

import io.github.cdsap.daemonitor.distribution.DistributionChannel
import io.github.cdsap.daemonitor.distribution.CapabilityPolicy
import io.github.cdsap.daemonitor.domain.model.LiveJvmHeap
import io.github.cdsap.daemonitor.domain.model.ProcessInfo
import io.github.cdsap.daemonitor.domain.model.ProcessType
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

private class CollectorFakeProcess(
    override val pid: Long,
    override val parentPid: Long = 1,
    override val name: String = "java",
    override val commandLine: String,
    override val workingDirectory: String = "/Users/dev/proj",
    override val rssBytes: Long = 512L * 1024 * 1024,
    override val startTimeMs: Long = 1_000,
    override val state: String = "RUNNING",
    override val userId: String = "501",
    override val cpuTimeMs: Long = 0,
) : ProcessInfo

private class RecordingHeapProbe : JvmHeapProbe {
    val probedPids = mutableListOf<Long>()

    override fun probe(pid: Long, sampledAtMs: Long): LiveJvmHeap {
        probedPids += pid
        return LiveJvmHeap.unavailable(sampledAtMs)
    }
}

class ProcessCollectorTest {
    @Test
    fun `channel policy blocks attach while preserving native and JVM process metrics`() {
        for (channel in DistributionChannel.entries) {
            val policy = CapabilityPolicy(channel)
            val probe = RecordingHeapProbe()
            val collector = ProcessCollector(
                clock = { 2_000L }, heapProbe = probe, logicalProcessors = 8,
                capabilities = policy,
                enumerateProcesses = { listOf(
                    CollectorFakeProcess(pid = 77, commandLine = "java -Xmx4g org.gradle.launcher.daemon.bootstrap.GradleDaemon 8.14.3"),
                    CollectorFakeProcess(pid = 88, name = "xcodebuild", commandLine = "xcodebuild -workspace App.xcworkspace build"),
                ) },
            )
            collector.use {
                val rows = it.currentProcesses()
                assertEquals(2, rows.size)
                assertTrue(rows.all { row -> row.rssMemoryMb == 512L })
                assertEquals(4096L, rows.first().maxHeapMb)
                assertEquals(if (policy.jvmDiagnostics) listOf(77L) else emptyList(), probe.probedPids)
                if (!policy.jvmDiagnostics) {
                    val heap = rows.first().liveHeap!!
                    assertEquals(null, heap.usedMb)
                    assertEquals(null, heap.committedMb)
                    assertEquals(null, heap.maxMb)
                    assertEquals(CapabilityPolicy.UNAVAILABLE_REASON,
                        io.github.cdsap.daemonitor.domain.LiveMetricLabels.liveHeapUsedDetail(rows.first()))
                }
            }
        }
    }


    @Test
    fun `ordinary same-user process does not invoke heap collection`() {
        val probe = RecordingHeapProbe()
        val collector = ProcessCollector(
            clock = { 2_000L },
            heapProbe = probe,
            logicalProcessors = 8,
            enumerateProcesses = {
                listOf(
                    CollectorFakeProcess(pid = 42, name = "node", commandLine = "node server.js"),
                )
            },
        )

        val processes = collector.currentProcesses()

        assertTrue(processes.isEmpty())
        assertTrue(probe.probedPids.isEmpty(), "non-Gradle process must not trigger Attach/JMX")
    }

    @Test
    fun `gradle daemon invokes heap collection after classification`() {
        val probe = RecordingHeapProbe()
        val collector = ProcessCollector(
            clock = { 2_000L },
            heapProbe = probe,
            logicalProcessors = 8,
            enumerateProcesses = {
                listOf(
                    CollectorFakeProcess(
                        pid = 77,
                        commandLine =
                            "java -Xmx4g org.gradle.launcher.daemon.bootstrap.GradleDaemon 8.14.3",
                    ),
                )
            },
        )

        val processes = collector.currentProcesses()

        assertEquals(1, processes.size)
        assertEquals(ProcessType.GRADLE_DAEMON, processes.single().type)
        assertEquals(listOf(77L), probe.probedPids)
    }

    @Test
    fun `gradle wrapper is retained without heap attachment`() {
        val probe = RecordingHeapProbe()
        val collector = ProcessCollector(
            clock = { 2_000L },
            heapProbe = probe,
            logicalProcessors = 8,
            enumerateProcesses = {
                listOf(
                    CollectorFakeProcess(
                        pid = 88,
                        commandLine = "java org.gradle.wrapper.GradleWrapperMain test",
                    ),
                )
            },
        )

        val processes = collector.currentProcesses()

        assertEquals(1, processes.size)
        assertEquals(ProcessType.GRADLE_WRAPPER, processes.single().type)
        assertTrue(probe.probedPids.isEmpty(), "wrappers must not trigger Attach/JMX")
    }

    @Test
    fun `bazel test and worker invoke heap collection`() {
        val probe = RecordingHeapProbe()
        val collector = ProcessCollector(
            clock = { 2_000L },
            heapProbe = probe,
            logicalProcessors = 8,
            enumerateProcesses = {
                listOf(
                    CollectorFakeProcess(
                        pid = 201,
                        commandLine =
                            "java -Dbazel.test_suite=demo.SlowTest " +
                                "com.google.testing.junit.runner.BazelTestRunner",
                    ),
                    CollectorFakeProcess(
                        pid = 202,
                        commandLine =
                            "java -jar /x/_bazel_dev/JavaBuilder_deploy.jar --persistent_worker",
                    ),
                )
            },
        )

        val processes = collector.currentProcesses()

        assertEquals(
            listOf(ProcessType.BAZEL_TEST, ProcessType.BAZEL_WORKER),
            processes.map { it.type },
        )
        assertEquals(listOf(201L, 202L), probe.probedPids)
    }

    @Test
    fun `native bazel test leaf requires BAZEL_TEST parent`() {
        val probe = RecordingHeapProbe()
        val native =
            "/Users/dev/Library/Caches/bazel/_bazel_dev/hash/sandbox/darwin-sandbox/11/execroot/_main/" +
                "bazel-out/bin/slow_test_/slow_test.runfiles/_main/slow_test_/slow_test"
        val collector = ProcessCollector(
            clock = { 2_000L },
            heapProbe = probe,
            logicalProcessors = 8,
            enumerateProcesses = {
                listOf(
                    CollectorFakeProcess(
                        pid = 10,
                        parentPid = 1,
                        commandLine = "bash external/bazel_tools/tools/test/test-setup.sh ./slow_test",
                    ),
                    CollectorFakeProcess(
                        pid = 11,
                        parentPid = 10,
                        commandLine = native,
                    ),
                    CollectorFakeProcess(
                        pid = 12,
                        parentPid = 1,
                        commandLine = native,
                    ),
                )
            },
        )

        val processes = collector.currentProcesses()

        assertEquals(
            listOf(ProcessType.BAZEL_TEST, ProcessType.BAZEL_TEST),
            processes.map { it.type },
        )
        assertEquals(listOf(10L, 11L), processes.map { it.pid })
    }
}
