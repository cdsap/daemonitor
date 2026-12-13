package io.github.cdsap.daemonitor.domain

import io.github.cdsap.daemonitor.domain.model.GradleProcess
import io.github.cdsap.daemonitor.domain.model.ProcessType
import io.github.cdsap.daemonitor.domain.model.Toolchain
import java.util.Locale

fun formatUptime(startMs: Long, nowMs: Long): String {
    val total = ((nowMs - startMs) / 1000).coerceAtLeast(0)
    val days = total / 86_400
    val hours = (total % 86_400) / 3_600
    val minutes = (total % 3_600) / 60
    val seconds = total % 60
    return when {
        days > 0 -> "${days}d ${hours}h"
        hours > 0 -> String.format(Locale.ROOT, "${hours}h %02dm", minutes)
        minutes > 0 -> String.format(Locale.ROOT, "${minutes}m %02ds", seconds)
        else -> "${seconds}s"
    }
}

fun formatBytes(bytes: Long): String = when {
    bytes >= 1024L * 1024L * 1024L -> String.format(Locale.ROOT, "%.1f GB", bytes / (1024.0 * 1024.0 * 1024.0))
    bytes >= 1024L * 1024L -> String.format(Locale.ROOT, "%.1f MB", bytes / (1024.0 * 1024.0))
    bytes >= 1024L -> String.format(Locale.ROOT, "%.1f KB", bytes / 1024.0)
    else -> "$bytes B"
}

/** Integer KB/MB and whole-number GB, matching `daemonitor-cli` session summaries. */
fun formatCompactBytes(bytes: Long): String = when {
    bytes < 0 -> "n/a"
    bytes >= 1024L * 1024L * 1024L -> {
        val gb = bytes / (1024.0 * 1024.0 * 1024.0)
        if (gb == gb.toLong().toDouble()) "${gb.toLong()} GB" else String.format(Locale.ROOT, "%.1f GB", gb)
    }
    bytes >= 1024L * 1024L -> "${bytes / (1024L * 1024L)} MB"
    bytes >= 1024L -> "${bytes / 1024L} KB"
    else -> "$bytes B"
}

fun ProcessType.displayLabel(): String = when (this) {
    ProcessType.GRADLE_DAEMON -> "Gradle daemon"
    ProcessType.GRADLE_WRAPPER -> "Gradle wrapper"
    ProcessType.KOTLIN_DAEMON -> "Kotlin daemon"
    ProcessType.KOTLIN_TOOLCHAIN -> "Kotlin Toolchain"
    ProcessType.BAZEL_SERVER -> "Bazel server"
    ProcessType.BAZEL_TEST -> "Bazel test"
    ProcessType.BAZEL_WORKER -> "Bazel worker"
    ProcessType.BAZEL_ACTION -> "Bazel action"
    ProcessType.TEST_WORKER -> "Gradle test worker"
    ProcessType.GRADLE_WORKER -> "Gradle worker"
    ProcessType.UNKNOWN_GRADLE_WORKER -> "Unknown Gradle worker"
    ProcessType.JAVA_GRADLE_RELATED -> "Java (Gradle)"
    ProcessType.XCODE_BUILD -> "Xcode build"
    ProcessType.XCODE_BUILD_SERVICE -> "Xcode build service"
    ProcessType.XCODE_COMPILER -> "Xcode compiler"
    ProcessType.XCODE_TOOL -> "Xcode tool"
}

/**
 * Toolchain-aware display label for a specific process instance (e.g. "Bazel Kotlin worker",
 * "Bazel Java worker", "Bazel Swift worker", "Swift compiler", "Clang compiler").
 */
fun GradleProcess.displayLabel(): String = when (type) {
    ProcessType.BAZEL_WORKER -> when (toolchain) {
        Toolchain.KOTLIN -> "Bazel Kotlin worker"
        Toolchain.JAVA -> "Bazel Java worker"
        Toolchain.SWIFT -> "Bazel Swift worker"
        Toolchain.CLANG -> "Bazel Clang worker"
        Toolchain.CPP -> "Bazel C++ worker"
        Toolchain.GO -> "Bazel Go worker"
        Toolchain.RUST -> "Bazel Rust worker"
        Toolchain.UNKNOWN -> type.displayLabel()
    }
    ProcessType.BAZEL_TEST -> when (toolchain) {
        Toolchain.KOTLIN -> "Bazel Kotlin test"
        Toolchain.JAVA -> "Bazel Java test"
        Toolchain.SWIFT -> "Bazel Swift test"
        Toolchain.CPP -> "Bazel C++ test"
        Toolchain.GO -> "Bazel Go test"
        Toolchain.RUST -> "Bazel Rust test"
        Toolchain.CLANG -> "Bazel Clang test"
        Toolchain.UNKNOWN -> type.displayLabel()
    }
    ProcessType.XCODE_COMPILER -> when (toolchain) {
        Toolchain.SWIFT -> "Swift compiler"
        Toolchain.CLANG -> "Clang compiler"
        else -> type.displayLabel()
    }
    else -> type.displayLabel()
}

fun displayProjectLabel(process: GradleProcess): String? {
    projectBasename(process.projectPath)?.let { return it }
    // A service/compiler cwd may be the Xcode bundle or a shared build directory.
    // It does not establish a project association.
    if (process.type in setOf(ProcessType.XCODE_BUILD_SERVICE, ProcessType.XCODE_COMPILER, ProcessType.XCODE_TOOL)) return null
    return projectBasename(process.workingDirectory)
}

/** Basename for either slash convention, including paths with trailing separators. */
fun projectBasename(path: String?): String? {
    val raw = path?.trim()?.takeIf { it.isNotEmpty() } ?: return null
    val trimmed = raw.trimEnd('/', '\\')
    if (trimmed.isEmpty()) return raw
    return trimmed.substringAfterLast('/').substringAfterLast('\\').ifEmpty { trimmed }
}
