package io.github.cdsap.daemonitor.domain.model

/** Classification of a Gradle-related process (U2). */
enum class ProcessType {
    GRADLE_DAEMON,
    GRADLE_WRAPPER,
    KOTLIN_DAEMON,
    /** Kotlin Toolchain CLI (`org.jetbrains.amper.cli.MainKt`) — ephemeral, not a daemon. */
    KOTLIN_TOOLCHAIN,
    /** Long-lived Bazel JVM server (`A-server.jar` + product/output_base markers). */
    BAZEL_SERVER,
    /**
     * Bazel test action: `BazelTestRunner` / `-Dbazel.test_suite=`, `tools/test/test-setup.sh`
     * (also on `process-wrapper` argv), or a sandboxed `.runfiles` native test binary
     * whose parent is already [BAZEL_TEST].
     */
    BAZEL_TEST,
    /** Bazel persistent worker (`--persistent_worker`, e.g. JavaBuilder / Kotlin / Swift). */
    BAZEL_WORKER,
    /** Native tool owned by a Bazel server, including sandboxed action executables. */
    BAZEL_ACTION,
    TEST_WORKER,
    GRADLE_WORKER,
    UNKNOWN_GRADLE_WORKER,
    JAVA_GRADLE_RELATED,
    XCODE_BUILD,
    XCODE_BUILD_SERVICE,
    XCODE_COMPILER,
    XCODE_TOOL,
}

/** JVM memory/GC flags parsed from a process command line (KTD-3). */
data class JvmArgs(
    val maxHeapMb: Long? = null,
    val minHeapMb: Long? = null,
    val gc: String? = null,
    val daemonFlags: List<String> = emptyList(),
)

/**
 * Live JVM heap snapshot from a diagnostic probe (Attach/JMX or Go `jcmd`/`jstat`), distinct
 * from OS RSS and the configured `-Xmx` limit on [GradleProcess.maxHeapMb].
 *
 * Missing values stay `null` — never coerced to zero — when [available] is false.
 */
data class LiveJvmHeap(
    val usedMb: Long? = null,
    val committedMb: Long? = null,
    val maxMb: Long? = null,
    val sampledAtMs: Long,
    val available: Boolean,
    val unavailableReason: String? = null,
) {
    companion object {
        fun unavailable(sampledAtMs: Long, reason: String? = null): LiveJvmHeap = LiveJvmHeap(
            usedMb = null,
            committedMb = null,
            maxMb = null,
            sampledAtMs = sampledAtMs,
            available = false,
            unavailableReason = reason,
        )
    }
}

data class JvmRawValue(val value: Double, val unit: String)

data class JvmMemoryPool(
    val name: String,
    val source: String?,
    val used: JvmRawValue?,
    val committed: JvmRawValue?,
    val max: JvmRawValue?,
    val peak: JvmRawValue? = null,
)

data class JvmClassMetrics(
    val loaded: Long?,
    val unloadedTotal: Long?,
    val loadedTotal: Long?,
    val timeSeconds: Double?,
)

data class JvmJitMetrics(
    val compiledCount: Long?,
    val failedCount: Long?,
    val invalidCount: Long?,
    val compilationTimeSeconds: Double?,
)

/**
 * Minimal, OSHI-independent view of one OS process. The OSHI adapter (ProcessCollector) maps
 * `oshi.software.os.OSProcess` onto this so the pure snapshot logic stays unit-testable.
 */
interface ProcessInfo {
    val pid: Long
    val parentPid: Long
    val name: String
    val commandLine: String
    /** Empty string when unreadable (e.g. cross-UID or SIP-restricted). */
    val workingDirectory: String
    val rssBytes: Long
    val startTimeMs: Long
    val state: String
    /** Effective UID owning the process; used to scope to the current user (KTD-6). */
    val userId: String
    /** Cumulative CPU time (kernel + user), in ms — basis for delta-CPU (KTD-4). */
    val cpuTimeMs: Long
}

/** Prior-poll CPU sample retained per process for delta computation (KTD-4). */
data class PriorSample(val cpuTimeMs: Long, val wallClockMs: Long)

/** One poll-time snapshot of a Gradle-related process. `commandLine` is already redacted (KTD-7). */
data class GradleProcess(
    val pid: Long,
    val parentPid: Long,
    val type: ProcessType,
    val buildSystem: BuildSystem = BuildSystem.fallback(type),
    val runtime: ProcessRuntime = ProcessRuntime.fallback(type),
    val toolchain: Toolchain = Toolchain.fallback(type),
    val commandLine: String,
    val workingDirectory: String?,
    val projectPath: String?,
    val cpuPercent: Double?,
    val cpuUserSecondsTotal: Double? = null,
    val cpuSystemSecondsTotal: Double? = null,
    val cpuTotalSecondsTotal: Double? = null,
    val cpuCoresUsed: Double? = null,
    val logicalProcessorCount: Long? = null,
    val rssMemoryMb: Long,
    val maxHeapMb: Long?,
    val minHeapMb: Long?,
    val gc: String?,
    val startTimeMs: Long,
    val status: String,
    /** True when the invocation carries an automation marker like `--non-interactive` (Gradle 9.6+). */
    val automated: Boolean = false,
    /**
     * Live heap from Attach/JMX or Go `jcmd`/`jstat` when available. Distinct from [rssMemoryMb]
     * (OS RSS) and [maxHeapMb] (configured `-Xmx`). Null means not reported; [LiveJvmHeap.available]
     * false means probed/typed but unavailable.
     */
    val liveHeap: LiveJvmHeap? = null,
    // Extended OS/JVM metrics supplied by daemonitor-cored. Null means unavailable on the
    // current platform or for the selected process; it is never a synthetic zero.
    val virtualMemoryMb: Long? = null,
    val swapMemoryMb: Long? = null,
    val proportionalBytes: Long? = null,
    val privateCommittedBytes: Long? = null,
    val physicalFootprintBytes: Long? = null,
    val peakResidentBytes: Long? = null,
    val threadCount: Long? = null,
    val readBytes: Long? = null,
    val writeBytes: Long? = null,
    val diskReadBytes: Long? = null,
    val diskWriteBytes: Long? = null,
    val readOperations: Long? = null,
    val writeOperations: Long? = null,
    val minorPageFaults: Long? = null,
    val majorPageFaults: Long? = null,
    val voluntaryContextSwitches: Long? = null,
    val involuntaryContextSwitches: Long? = null,
    val openFileDescriptors: Long? = null,
    val metaspaceUsedMb: Long? = null,
    val metaspaceCommittedMb: Long? = null,
    val youngGcCount: Long? = null,
    val youngGcTimeMs: Long? = null,
    /** Cumulative `jstat -gc` times in seconds; null means unavailable. */
    val youngGcTimeSeconds: Double? = null,
    val fullGcTimeSeconds: Double? = null,
    val concurrentGcTimeSeconds: Double? = null,
    val totalGcTimeSeconds: Double? = null,
    val oldGcCount: Long? = null,
    val oldGcTimeMs: Long? = null,
    val javaVersion: String? = null,
    val javaRuntimeVersion: String? = null,
    val javaVendor: String? = null,
    val javaVmName: String? = null,
    val javaVmVersion: String? = null,
    val osName: String? = null,
    val osArch: String? = null,
    val activeProcessorCount: Long? = null,
    val memoryPools: List<JvmMemoryPool> = emptyList(),
    val codeCache: List<JvmMemoryPool> = emptyList(),
    val jit: JvmJitMetrics? = null,
    val resourceScope: String? = null,
    val resourceConstraints: ResourceConstraints = ResourceConstraints(),
    val ownerPid: Long? = null,
    val ownerStartTimeMs: Long? = null,
    /** Inclusive Bazel subtree totals; own-process RSS and CPU remain separate. */
    val subtreeRssMemoryMb: Long? = null,
    val subtreeCpuPercent: Double? = null,
    val activeWorkerCount: Long? = null,
    val activeSandboxedActionCount: Long? = null,
    val classes: JvmClassMetrics? = null,
    /** Bazel `--output_base` and `--install_base` paths reported by `cored` for `BAZEL_SERVER`. */
    val bazelOutputBase: String? = null,
    val bazelInstallBase: String? = null,
) {
    val isJvm: Boolean get() = runtime == ProcessRuntime.JVM
}
