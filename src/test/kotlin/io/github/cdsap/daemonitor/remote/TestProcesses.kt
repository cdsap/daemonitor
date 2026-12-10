package io.github.cdsap.daemonitor.remote

import java.nio.file.Path

/** A child that writes nothing and stays alive until it is destroyed. */
internal fun quietPauseProcess(): Process = javaMain("io.github.cdsap.daemonitor.remote.QuietPause")

/** A child that prints [lines] to stderr and exits. */
internal fun stderrExitProcess(vararg lines: String): Process =
    javaMain("io.github.cdsap.daemonitor.remote.StderrExit", *lines)

private fun javaMain(mainClass: String, vararg args: String): Process {
    val bin = if (System.getProperty("os.name").lowercase().contains("win")) "java.exe" else "java"
    val java = Path.of(System.getProperty("java.home"), "bin", bin).toString()
    return ProcessBuilder(listOf(java, "-cp", System.getProperty("java.class.path"), mainClass) + args).start()
}

object QuietPause {
    @JvmStatic
    fun main(args: Array<String>) {
        Thread.sleep(30_000)
    }
}

object StderrExit {
    @JvmStatic
    fun main(args: Array<String>) {
        args.forEach { System.err.println(it) }
        System.exit(1)
    }
}
