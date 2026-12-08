package io.github.cdsap.daemonitor.application

/** An SSH config alias. The value is a host token, never a command, path, or secret. */
fun parseSshAlias(raw: String): String? {
    if (raw.any { it == '\n' || it == '\r' || it == '\t' }) return null
    val alias = raw.trim()
    if (alias.length !in 1..128 || alias.first() == '-') return null
    if (alias.any { !it.isAsciiAliasChar() }) return null
    return alias
}

private fun Char.isAsciiAliasChar(): Boolean = when (this) {
    in 'a'..'z', in 'A'..'Z', in '0'..'9', '.', '_', '@', ':', '-' -> true
    else -> false
}

/** argv for the fixed remote bridge. Null when the alias is not allowed. */
fun sshBridgeArgv(alias: String): List<String>? {
    val safe = parseSshAlias(alias) ?: return null
    return listOf(
        "ssh",
        "-o", "BatchMode=yes",
        "-o", "StrictHostKeyChecking=yes",
        "-o", "UpdateHostKeys=no",
        "-o", "ForwardAgent=no",
        "-o", "ClearAllForwardings=yes",
        "--",
        safe,
        "daemonitor-cored",
        "remote-bridge",
    )
}

fun isStrictSshFailure(message: String): Boolean {
    val text = message.lowercase()
    return "host key verification failed" in text ||
        "remote host identification has changed" in text ||
        "permission denied" in text ||
        "connection refused" in text
}
