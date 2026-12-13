package io.github.cdsap.daemonitor.domain.model

enum class BuildSystem {
    GRADLE,
    BAZEL,
    XCODE,
    AMPER,
    UNKNOWN,
    ;

    fun displayName(): String = when (this) {
        GRADLE -> "Gradle"
        BAZEL -> "Bazel"
        XCODE -> "Xcode"
        AMPER -> "Kotlin Toolchain"
        UNKNOWN -> "Other / Unknown"
    }

    companion object {
        val DISPLAY_ORDER: List<BuildSystem> = listOf(GRADLE, BAZEL, XCODE, AMPER, UNKNOWN)

        fun parse(raw: String?): BuildSystem? {
            if (raw.isNullOrBlank()) return null
            return when (raw.trim().uppercase()) {
                "GRADLE" -> GRADLE
                "BAZEL" -> BAZEL
                "XCODE" -> XCODE
                "AMPER", "KOTLIN_TOOLCHAIN", "KOTLIN-TOOLCHAIN" -> AMPER
                "UNKNOWN", "OTHER" -> UNKNOWN
                else -> null
            }
        }

        /**
         * Conservative fallback when consuming older snapshots or historical rows without explicit
         * attribution. Unattributed [ProcessType.KOTLIN_DAEMON] remains [UNKNOWN].
         */
        fun fallback(type: ProcessType): BuildSystem = when (type) {
            ProcessType.GRADLE_DAEMON,
            ProcessType.GRADLE_WRAPPER,
            ProcessType.TEST_WORKER,
            ProcessType.GRADLE_WORKER,
            ProcessType.UNKNOWN_GRADLE_WORKER,
            ProcessType.JAVA_GRADLE_RELATED,
            -> GRADLE
            ProcessType.BAZEL_SERVER,
            ProcessType.BAZEL_TEST,
            ProcessType.BAZEL_WORKER,
            ProcessType.BAZEL_ACTION,
            -> BAZEL
            ProcessType.XCODE_BUILD,
            ProcessType.XCODE_BUILD_SERVICE,
            ProcessType.XCODE_COMPILER,
            ProcessType.XCODE_TOOL,
            -> XCODE
            ProcessType.KOTLIN_TOOLCHAIN -> AMPER
            ProcessType.KOTLIN_DAEMON -> UNKNOWN
        }
    }
}

enum class ProcessRuntime {
    JVM,
    NATIVE,
    UNKNOWN,
    ;

    fun displayName(): String = when (this) {
        JVM -> "JVM"
        NATIVE -> "Native"
        UNKNOWN -> "Unknown"
    }

    companion object {
        fun parse(raw: String?): ProcessRuntime? {
            if (raw.isNullOrBlank()) return null
            return when (raw.trim().uppercase()) {
                "JVM" -> JVM
                "NATIVE" -> NATIVE
                "UNKNOWN" -> UNKNOWN
                else -> null
            }
        }

        /**
         * Conservative fallback for legacy snapshots without explicit runtime metadata.
         * Ambiguous Bazel workers/tests and Gradle wrappers remain [UNKNOWN].
         */
        fun fallback(type: ProcessType): ProcessRuntime = when (type) {
            ProcessType.GRADLE_DAEMON,
            ProcessType.KOTLIN_DAEMON,
            ProcessType.KOTLIN_TOOLCHAIN,
            ProcessType.BAZEL_SERVER,
            ProcessType.TEST_WORKER,
            ProcessType.GRADLE_WORKER,
            ProcessType.UNKNOWN_GRADLE_WORKER,
            ProcessType.JAVA_GRADLE_RELATED,
            -> JVM
            ProcessType.BAZEL_ACTION,
            ProcessType.XCODE_BUILD,
            ProcessType.XCODE_BUILD_SERVICE,
            ProcessType.XCODE_COMPILER,
            ProcessType.XCODE_TOOL,
            -> NATIVE
            ProcessType.BAZEL_WORKER,
            ProcessType.BAZEL_TEST,
            ProcessType.GRADLE_WRAPPER,
            -> UNKNOWN
        }
    }
}

enum class Toolchain {
    JAVA,
    KOTLIN,
    SWIFT,
    CLANG,
    CPP,
    GO,
    RUST,
    UNKNOWN,
    ;

    fun displayName(): String = when (this) {
        JAVA -> "Java"
        KOTLIN -> "Kotlin"
        SWIFT -> "Swift"
        CLANG -> "Clang"
        CPP -> "C++"
        GO -> "Go"
        RUST -> "Rust"
        UNKNOWN -> "Unknown"
    }

    companion object {
        fun parse(raw: String?): Toolchain? {
            if (raw.isNullOrBlank()) return null
            return when (raw.trim().uppercase()) {
                "JAVA" -> JAVA
                "KOTLIN", "KT" -> KOTLIN
                "SWIFT" -> SWIFT
                "CLANG" -> CLANG
                "CPP", "C++" -> CPP
                "GO", "GOLANG" -> GO
                "RUST" -> RUST
                "UNKNOWN" -> UNKNOWN
                else -> null
            }
        }

        fun fallback(type: ProcessType): Toolchain = when (type) {
            ProcessType.KOTLIN_DAEMON,
            ProcessType.KOTLIN_TOOLCHAIN,
            -> KOTLIN
            else -> UNKNOWN
        }
    }
}

enum class RuntimeComposition {
    EMPTY,
    JVM_ONLY,
    NATIVE_ONLY,
    MIXED,
    UNKNOWN_ONLY,
    ;

    companion object {
        fun of(processes: List<GradleProcess>): RuntimeComposition {
            if (processes.isEmpty()) return EMPTY
            var hasJvm = false
            var hasNative = false
            var hasUnknown = false
            for (p in processes) {
                when (p.runtime) {
                    ProcessRuntime.JVM -> hasJvm = true
                    ProcessRuntime.NATIVE -> hasNative = true
                    ProcessRuntime.UNKNOWN -> hasUnknown = true
                }
            }
            return when {
                hasJvm && !hasNative && !hasUnknown -> JVM_ONLY
                hasNative && !hasJvm && !hasUnknown -> NATIVE_ONLY
                hasUnknown && !hasJvm && !hasNative -> UNKNOWN_ONLY
                else -> MIXED
            }
        }
    }
}

data class ResourceSummary(
    val processCount: Int,
    val totalRssMb: Long,
    val totalCpuPercent: Double?,
    val totalFootprintBytes: Long? = null,
)

/**
 * Double-count-free resource aggregation matching Go `model.AggregateResources`.
 * Consistent across Flat mode, Grouped mode, section collapse/expand, and sorting.
 */
object ProcessResourceAggregator {
    private data class Identity(val pid: Long, val startTimeMs: Long)

    fun aggregate(processes: List<GradleProcess>): ResourceSummary {
        if (processes.isEmpty()) return ResourceSummary(0, 0L, null)
        val seen = LinkedHashSet<Identity>(processes.size)
        val unique = ArrayList<GradleProcess>(processes.size)
        val bazelSubtreeOwners = HashMap<Long, Long>()

        for (p in processes) {
            val id = Identity(p.pid, p.startTimeMs)
            if (seen.add(id)) {
                unique += p
                if (p.type == ProcessType.BAZEL_SERVER && p.subtreeRssMemoryMb != null) {
                    bazelSubtreeOwners[p.pid] = p.startTimeMs
                }
            }
        }

        var totalRss = 0L
        var totalCpu = 0.0
        var hasCpu = false
        var totalFootprint = 0L
        var hasFootprint = false
        for (p in unique) {
            if (p.physicalFootprintBytes != null) {
                totalFootprint += p.physicalFootprintBytes
                hasFootprint = true
            }
        }

        for (p in unique) {
            if (p.type == ProcessType.BAZEL_SERVER && p.subtreeRssMemoryMb != null) {
                totalRss += p.subtreeRssMemoryMb
                if (p.subtreeCpuPercent != null) {
                    totalCpu += p.subtreeCpuPercent
                    hasCpu = true
                }
                continue
            }
            val ownerPid = p.ownerPid
            if (ownerPid != null && ownerPid != 0L) {
                val ownerStart = bazelSubtreeOwners[ownerPid]
                if (ownerStart != null) {
                    val childOwnerStart = p.ownerStartTimeMs ?: 0L
                    if (childOwnerStart == 0L || ownerStart == 0L || childOwnerStart == ownerStart) {
                        continue
                    }
                }
            }
            totalRss += p.rssMemoryMb
            if (p.cpuPercent != null) {
                totalCpu += p.cpuPercent
                hasCpu = true
            }
        }

        return ResourceSummary(
            processCount = unique.size,
            totalRssMb = totalRss,
            totalCpuPercent = if (hasCpu) totalCpu else null,
            totalFootprintBytes = if (hasFootprint) totalFootprint else null,
        )
    }
}
