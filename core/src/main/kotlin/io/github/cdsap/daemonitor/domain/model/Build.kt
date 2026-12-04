package io.github.cdsap.daemonitor.domain.model

/** Final state of a build invocation (U5). */
enum class FinalStatus {
    SUCCESS,
    FAILED,
    /** Bracket closed with no outcome line in the daemon log (outcome relayed only to the client). */
    COMPLETED_NO_OUTCOME,
    /** Daemon PID disappeared mid-build. */
    INTERRUPTED,
}

/** How confidently a retained build can be associated with one daemon lifetime. */
enum class DaemonIdentityConfidence {
    /** The Gradle daemon UID was read from DefaultDaemonContext. */
    EXACT,
    /** No UID was retained, so callers must treat PID matching as a compatibility fallback. */
    UNKNOWN,
}

/**
 * One confirmed build invocation, reconstructed by correlating daemon-log events with poll
 * samples (U5). A daemon serves many of these over its PID lifetime (KTD-1). `commandLine` and
 * `logSnippet` are already redacted (KTD-7). Peak/avg fields are null for sub-poll builds (KTD-2).
 */
data class Build(
    val buildId: String,
    val daemonPid: Long,
    /** Daemon-context-derived identity (uid), stable across PID churn — NOT the project path (HTD). */
    val daemonIdentity: String?,
    val commandLine: String?,
    val workingDirectory: String?,
    val projectPath: String?,
    val startTimeMs: Long,
    val endTimeMs: Long?,
    val durationSeconds: Double?,
    val peakMemoryMb: Long?,
    val avgMemoryMb: Long?,
    val peakCpuPercent: Double?,
    val inferredSource: Source,
    val finalStatus: FinalStatus,
    val logSnippet: String?,
    /** Named AI agent inferred from the build's env-var names, or null if none detected (U6). */
    val agent: String? = null,
    /** LLM provider for the agent: a concrete name, "configurable", or "unknown"; null if no agent. */
    val agentProvider: String? = null,
    /** GRADLE (daemon log) or BAZEL (opportunistic BEP / command.profile.gz). Defaults GRADLE for legacy rows. */
    val tool: BuildTool = BuildTool.GRADLE,
    /** Parsed `command.profile.gz` summary when present on Bazel builds. */
    val bazelProfile: BazelProfileSummary? = null,
    /** Parsed BEP `bazel_build_details` metrics projection when present on Bazel builds. */
    val bazelDetails: BazelDetailsSummary? = null,
    /** Parsed per-process build-window RSS/heap/GC deltas when present. */
    val windowSummaries: List<BazelWindowSummary> = emptyList(),
    /** Persisted native observation rollup, absent for older Xcode records. */
    val sessionSummary: BuildSessionSummary? = null,
) {
    val daemonIdentityConfidence: DaemonIdentityConfidence
        get() = if (daemonIdentity.isNullOrBlank()) {
            DaemonIdentityConfidence.UNKNOWN
        } else {
            DaemonIdentityConfidence.EXACT
        }
}
