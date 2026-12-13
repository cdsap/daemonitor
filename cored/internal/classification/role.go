package classification

import (
	"regexp"

	"github.com/cdsap/daemonitor/cored/internal/commandline"
)

var (
	gradleDaemon       = regexp.MustCompile(`org\.gradle\.launcher\.daemon\.bootstrap\.GradleDaemon|GradleDaemon`)
	kotlinDaemon       = regexp.MustCompile(`org\.jetbrains\.kotlin\.daemon|KotlinCompileDaemon`)
	kotlinToolchain    = regexp.MustCompile(`org\.jetbrains\.amper\.cli\.MainKt`)
	gradleWorker       = regexp.MustCompile(`worker\.org\.gradle\.process\.internal\.worker\.GradleWorkerMain|org\.gradle\.process\.internal\.worker\.GradleWorkerMain`)
	gradleTestExecutor = regexp.MustCompile(`Gradle Test Executor`)
	gradleWorkerDaemon = regexp.MustCompile(`Gradle Worker Daemon`)
	wrapper            = regexp.MustCompile(`org\.gradle\.wrapper\.GradleWrapperMain|gradle-wrapper\.jar|org\.gradle\.appname=gradlew|(^|[\s/])gradlew(\s|$)`)
	javaBin            = regexp.MustCompile(`(^|[\s/])java(\s|$)`)
	gradleRuntime      = regexp.MustCompile(`(-Dorg\.gradle\.|org\.gradle\.(launcher|process|tooling|internal|api|workers)\.|GradleWorkerMain)`)
	// Bazel 9.x server argv: -jar …/A-server.jar plus --product_name=Bazel and/or --output_base=.
	// Unix (/) and Windows (\) separators; optional closing quote on the jar token.
	bazelServerJar = regexp.MustCompile(`(^|[\s/\\])A-server\.jar["']?(?:\s|$)`)
	// Require end-of-token after Bazel so --product_name=Bazelisk does not match.
	bazelServerMarker = regexp.MustCompile(`--product_name=Bazel(?:\s|$)|--output_base=`)
	// Test-action markers (Java/Kotlin/Go/iOS probes): BazelTestRunner / -Dbazel.test_suite= ;
	// tools/test/test-setup.sh (also on process-wrapper argv). Native/iOS runfiles leaves use
	// sandbox+.runfiles only when the parent is already BAZEL_TEST (see PromoteBazelNativeTest).
	bazelTestRunner = regexp.MustCompile(`com\.google\.testing\.junit\.runner\.BazelTestRunner|-Dbazel\.test_suite=`)
	bazelTestSetup  = regexp.MustCompile(`(^|[\s/\\])tools/test/test-setup\.sh(?:\s|$)`)
	bazelSandbox    = regexp.MustCompile(`(^|[\s/\\])(?:darwin|linux|processwrapper)-sandbox(?:/|\\)|(^|[\s/\\])sandbox(?:/|\\)`)
	bazelRunfiles   = regexp.MustCompile(`\.runfiles(?:/|\\)`)
	// Persistent workers (JavaBuilder / Kotlin / Swift), not the test process.
	bazelPersistentWorker = regexp.MustCompile(`--persistent_worker(?:\s|$)`)
	bazelWorkerMarker     = regexp.MustCompile(`JavaBuilder_deploy\.jar|io\.bazel\.|rules_kotlin|rules_swift|_bazel_|external/rules_java`)
)

// Classify mirrors Kotlin GradleProcessClassifier, plus Bazel server / test / worker recognition.
func Classify(commandLine string) string {
	switch {
	case gradleDaemon.MatchString(commandLine):
		return "GRADLE_DAEMON"
	case kotlinToolchain.MatchString(commandLine):
		return "KOTLIN_TOOLCHAIN"
	case bazelServerJar.MatchString(commandLine) && bazelServerMarker.MatchString(commandLine):
		return "BAZEL_SERVER"
	case isBazelTest(commandLine):
		return "BAZEL_TEST"
	case isBazelWorker(commandLine):
		return "BAZEL_WORKER"
	case kotlinDaemon.MatchString(commandLine):
		return "KOTLIN_DAEMON"
	case gradleWorker.MatchString(commandLine):
		switch {
		case gradleTestExecutor.MatchString(commandLine):
			return "TEST_WORKER"
		case gradleWorkerDaemon.MatchString(commandLine):
			return "GRADLE_WORKER"
		default:
			return "UNKNOWN_GRADLE_WORKER"
		}
	case wrapper.MatchString(commandLine):
		return "GRADLE_WRAPPER"
	case javaBin.MatchString(commandLine) && gradleRuntime.MatchString(commandLine):
		return "JAVA_GRADLE_RELATED"
	default:
		return ClassifyXcode(commandLine)
	}
}

func isBazelTest(commandLine string) bool {
	return bazelTestRunner.MatchString(commandLine) || bazelTestSetup.MatchString(commandLine)
}

// IsBazelNativeTestCandidate is the argv half of a native Bazel test leaf (sandbox +
// .runfiles, not a persistent worker). Must be paired with a BAZEL_TEST parent.
func IsBazelNativeTestCandidate(commandLine string) bool {
	return !bazelPersistentWorker.MatchString(commandLine) &&
		bazelSandbox.MatchString(commandLine) &&
		bazelRunfiles.MatchString(commandLine)
}

// PromoteBazelNativeTest returns BAZEL_TEST when cmdline looks like a sandboxed
// runfiles test binary and its parent is already classified as BAZEL_TEST
// (typically tools/test/test-setup.sh). Argv alone is not enough.
func PromoteBazelNativeTest(commandLine, parentKind string) string {
	if parentKind == "BAZEL_TEST" && IsBazelNativeTestCandidate(commandLine) {
		return "BAZEL_TEST"
	}
	return ""
}

// PromoteBazelNativeAction requires a validated Bazel owner at the call site.
// Known native tools also run without sandboxes. Arbitrary action executables
// require a sandbox ancestor; wrapper spines remain hidden rollup samples.
func PromoteBazelNativeAction(commandLine string, sandboxed bool) string {
	base := commandline.CommandExecutable(commandLine)
	if base == "" || isWrapperExecutable(base) || isJVMExecutable(base) {
		return ""
	}
	if sandboxed || IsBazelCompiler(commandLine) {
		return "BAZEL_ACTION"
	}
	return ""
}

// IsBazelCompiler matches executable names, never compiler names in arguments.
func IsBazelCompiler(commandLine string) bool {
	switch commandline.CommandExecutable(commandLine) {
	case "clang", "clang++", "gcc", "g++", "cc", "c++", "cc1", "cc1plus", "collect2",
		"swiftc", "javac", "kotlinc", "rustc", "ld", "ld.gold", "ld.lld":
		return true
	}
	return false
}

func isBazelWorker(commandLine string) bool {
	return bazelPersistentWorker.MatchString(commandLine) && bazelWorkerMarker.MatchString(commandLine)
}
