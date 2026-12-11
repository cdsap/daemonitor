package io.github.cdsap.daemonitor.remote

import io.github.cdsap.daemonitor.application.parseSshAlias
import java.nio.file.Files
import java.nio.file.Path
import kotlin.io.path.exists
import kotlin.io.path.readLines
import kotlin.io.path.writeLines
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

sealed interface HostTarget {
    data object ThisMachine : HostTarget
    data class Remote(val alias: String) : HostTarget
}

enum class HostPhase { Ready, Connecting, Failed, Stale }

data class HostUiState(
    val aliases: List<String> = emptyList(),
    val target: HostTarget = HostTarget.ThisMachine,
    val phase: HostPhase = HostPhase.Ready,
    val message: String? = null,
    val generation: Long = 0,
)

/** Saved SSH aliases and the one active host. A late result from an older generation is ignored. */
class HostDirectory(private val store: SshAliasStore) {
    private val _state = MutableStateFlow(HostUiState(aliases = store.load()))
    val state: StateFlow<HostUiState> = _state.asStateFlow()

    fun select(target: HostTarget): Long {
        val current = _state.value
        val next = current.copy(
            target = target,
            generation = current.generation + 1,
            message = null,
            phase = if (target is HostTarget.Remote) HostPhase.Connecting else HostPhase.Ready,
        )
        _state.value = next
        return next.generation
    }

    fun accept(generation: Long): Boolean {
        val current = _state.value
        if (generation != current.generation) return false
        _state.value = current.copy(phase = HostPhase.Ready, message = null)
        return true
    }

    /** Returns false when this generation is no longer selected, so the caller drops the result. */
    fun fail(generation: Long, message: String, retry: Boolean): Boolean {
        val current = _state.value
        if (generation != current.generation) return false
        _state.value = current.copy(
            phase = if (retry) HostPhase.Stale else HostPhase.Failed,
            message = message,
        )
        return true
    }

    fun addAlias(raw: String): Boolean {
        val alias = parseSshAlias(raw) ?: return false
        val current = _state.value
        if (alias in current.aliases) return true
        val aliases = current.aliases + alias
        store.save(aliases)
        _state.value = current.copy(aliases = aliases)
        return true
    }

    fun removeAlias(alias: String): Boolean {
        val current = _state.value
        if (alias !in current.aliases) return false
        val aliases = current.aliases - alias
        store.save(aliases)
        _state.value = current.copy(aliases = aliases)
        return true
    }
}

/** Alias names only. A null path keeps the catalog in memory for tests. */
class SshAliasStore(private val path: Path? = null) {
    fun load(): List<String> {
        if (path == null || !path.exists()) return emptyList()
        return path.readLines().mapNotNull { parseSshAlias(it) }.distinct()
    }

    fun save(aliases: List<String>) {
        val safe = aliases.mapNotNull { parseSshAlias(it) }.distinct()
        if (path == null) return
        path.parent?.let { Files.createDirectories(it) }
        path.writeLines(safe)
    }
}
