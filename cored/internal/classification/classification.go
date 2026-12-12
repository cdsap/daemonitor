package classification

import (
	"regexp"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/commandline"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

// OwnershipInfo captures validated process ancestry signals from a poll snapshot.
type OwnershipInfo struct {
	BazelOwnerPID     int32
	HasGradleAncestor bool
	HasAmperAncestor  bool
	HasXcodeAncestor  bool
}

// Classification bundles all four orthogonal process classification properties.
type Classification struct {
	Type        string
	BuildSystem model.BuildSystem
	Runtime     model.ProcessRuntime
	Toolchain   model.Toolchain
}

var (
	bazelKotlinMarker = regexp.MustCompile(`rules_kotlin|io\.bazel\.kotlin|KotlinBuilder`)
	kotlinToolchainRe = regexp.MustCompile(`rules_kotlin|io\.bazel\.kotlin|KotlinBuilder|org\.jetbrains\.kotlin\.(cli|daemon)|KotlinCompileDaemon|(^|[\s/\\])kotlinc(?:-[a-z]+)?(?:\s|$)`)
	javaToolchainRe   = regexp.MustCompile(`JavaBuilder_deploy\.jar|VanillaJavaBuilder|external/rules_java|rules_java|(^|[\s/\\])javac(?:\s|$)`)
	swiftToolchainRe  = regexp.MustCompile(`rules_swift|SwiftWorker|(^|[\s/\\])swift(?:c|-frontend|-driver|_worker)(?:\s|$)`)
	cppToolchainRe    = regexp.MustCompile(`rules_cc|(^|[\s/\\])(?:cc_test|cpp_test)(?:\s|$)`)
	goToolchainRe     = regexp.MustCompile(`rules_go|(^|[\s/\\])go_test(?:\s|$)`)
	rustToolchainRe   = regexp.MustCompile(`rules_rust|(^|[\s/\\])(?:rustc|cargo)(?:\s|$)`)
	bazelCmdMarker    = regexp.MustCompile(`_bazel_|rules_kotlin|bazel-out(?:/|\\)|bazel-bin(?:/|\\)`)
	amperCmdMarker    = regexp.MustCompile(`org\.jetbrains\.amper|(?:/|\\)amper(?:/|\\)`)
	gradleKotlinOwner = regexp.MustCompile(`-Dorg\.gradle\.|org\.gradle\.(launcher|process|tooling|internal|api|workers)\.|kotlin-daemon-client|(?:/|\\)\.gradle(?:/|\\)daemon(?:/|\\)`)
)

// ClassifyProcess executes the full multi-dimensional classification pipeline:
// role/type, ownership-aware build system, independent runtime, and conservative toolchain.
func ClassifyProcess(kind, commandLine, executable string, owner OwnershipInfo) Classification {
	return Classification{
		Type:        kind,
		BuildSystem: ClassifyBuildSystem(kind, commandLine, owner),
		Runtime:     ClassifyRuntime(kind, commandLine, executable),
		Toolchain:   ClassifyToolchain(kind, commandLine, executable),
	}
}

// ClassifyBuildSystem determines process ownership using validated ancestry first,
// falling back to unambiguous process signatures. Generic language/compiler markers
// never override explicit validated ownership.
func ClassifyBuildSystem(kind, commandLine string, owner OwnershipInfo) model.BuildSystem {
	switch {
	case owner.BazelOwnerPID != 0:
		return model.BuildSystemBazel
	case owner.HasAmperAncestor:
		return model.BuildSystemAmper
	case owner.HasGradleAncestor:
		return model.BuildSystemGradle
	case owner.HasXcodeAncestor:
		return model.BuildSystemXcode
	}

	switch kind {
	case "BAZEL_SERVER", "BAZEL_WORKER", "BAZEL_TEST", "BAZEL_ACTION":
		return model.BuildSystemBazel
	case "KOTLIN_TOOLCHAIN":
		return model.BuildSystemAmper
	case "GRADLE_DAEMON", "GRADLE_WRAPPER", "TEST_WORKER", "GRADLE_WORKER", "UNKNOWN_GRADLE_WORKER", "JAVA_GRADLE_RELATED":
		return model.BuildSystemGradle
	case TypeXcodeBuild, TypeXcodeBuildService, TypeXcodeCompiler, TypeXcodeTool:
		return model.BuildSystemXcode
	case "KOTLIN_DAEMON":
		switch {
		case bazelCmdMarker.MatchString(commandLine):
			return model.BuildSystemBazel
		case amperCmdMarker.MatchString(commandLine):
			return model.BuildSystemAmper
		case gradleKotlinOwner.MatchString(commandLine):
			return model.BuildSystemGradle
		default:
			return model.BuildSystemUnknown
		}
	default:
		return model.BuildSystemUnknown
	}
}

// ClassifyRuntime determines whether the observed process executes on a JVM or natively,
// independently of build system ownership and without requiring JVM probes.
func ClassifyRuntime(kind, commandLine, executable string) model.ProcessRuntime {
	exeBase := ""
	if strings.TrimSpace(executable) != "" {
		exeBase = commandline.ExecutableBase(executable)
	}
	cmdBase := commandline.CommandExecutable(commandLine)

	// Shell/sandbox wrappers launching Java are native processes, not JVMs.
	if exeBase != "" {
		if isWrapperExecutable(exeBase) {
			return model.RuntimeNative
		}
		if isJVMExecutable(exeBase) {
			return model.RuntimeJVM
		}
		if kind == "BAZEL_SERVER" {
			return model.RuntimeJVM
		}
		return model.RuntimeNative
	}

	// No OS executable path available: inspect argv[0] and unambiguous runtime signatures.
	if isWrapperExecutable(cmdBase) {
		return model.RuntimeNative
	}
	if isJVMExecutable(cmdBase) {
		return model.RuntimeJVM
	}

	switch kind {
	case "GRADLE_DAEMON", "KOTLIN_DAEMON", "KOTLIN_TOOLCHAIN", "BAZEL_SERVER",
		"TEST_WORKER", "GRADLE_WORKER", "UNKNOWN_GRADLE_WORKER", "JAVA_GRADLE_RELATED":
		return model.RuntimeJVM
	case "BAZEL_ACTION", TypeXcodeBuild, TypeXcodeBuildService, TypeXcodeCompiler, TypeXcodeTool:
		return model.RuntimeNative
	case "BAZEL_WORKER", "BAZEL_TEST":
		if bazelTestSetup.MatchString(commandLine) || isKnownNativeToolExecutable(cmdBase) {
			return model.RuntimeNative
		}
		if hasDirectJVMWorkerOrTestMarker(commandLine) {
			return model.RuntimeJVM
		}
		if IsBazelNativeTestCandidate(commandLine) {
			return model.RuntimeNative
		}
		return model.RuntimeUnknown
	case "GRADLE_WRAPPER":
		return model.RuntimeUnknown
	default:
		return model.RuntimeUnknown
	}
}

// ClassifyToolchain conservatively identifies the compiler or language toolchain when
// reliable executable or command-line evidence exists.
func ClassifyToolchain(kind, commandLine, executable string) model.Toolchain {
	exeBase := ""
	if strings.TrimSpace(executable) != "" {
		exeBase = commandline.ExecutableBase(executable)
	}
	cmdBase := commandline.CommandExecutable(commandLine)

	if kind == "KOTLIN_DAEMON" || kind == "KOTLIN_TOOLCHAIN" {
		return model.ToolchainKotlin
	}

	switch exeBase {
	case "kotlinc", "kotlinc-jvm", "kotlinc-native":
		return model.ToolchainKotlin
	case "javac":
		return model.ToolchainJava
	case "swiftc", "swift-frontend", "swift-driver", "swift_worker":
		return model.ToolchainSwift
	case "clang", "clang++", "clang-stat-cache":
		return model.ToolchainClang
	case "gcc", "g++", "cc", "c++", "cc1", "cc1plus", "collect2":
		return model.ToolchainCPP
	case "rustc", "cargo":
		return model.ToolchainRust
	}

	switch cmdBase {
	case "kotlinc", "kotlinc-jvm", "kotlinc-native":
		return model.ToolchainKotlin
	case "javac":
		return model.ToolchainJava
	case "swiftc", "swift-frontend", "swift-driver", "swift_worker":
		return model.ToolchainSwift
	case "clang", "clang++", "clang-stat-cache":
		return model.ToolchainClang
	case "gcc", "g++", "cc", "c++", "cc1", "cc1plus", "collect2":
		return model.ToolchainCPP
	case "rustc", "cargo":
		return model.ToolchainRust
	}

	// Generic build system daemons/servers/wrappers do not represent a single toolchain.
	switch kind {
	case "GRADLE_DAEMON", "GRADLE_WRAPPER", "BAZEL_SERVER", TypeXcodeBuild, TypeXcodeBuildService:
		return model.ToolchainUnknown
	}

	switch {
	case kotlinToolchainRe.MatchString(commandLine):
		return model.ToolchainKotlin
	case swiftToolchainRe.MatchString(commandLine):
		return model.ToolchainSwift
	case javaToolchainRe.MatchString(commandLine):
		return model.ToolchainJava
	case rustToolchainRe.MatchString(commandLine):
		return model.ToolchainRust
	case goToolchainRe.MatchString(commandLine):
		return model.ToolchainGo
	case cppToolchainRe.MatchString(commandLine):
		return model.ToolchainCPP
	default:
		return model.ToolchainUnknown
	}
}

// NeedsExecutableForClassification reports whether OS executable inspection is needed
// to disambiguate runtime or telemetry eligibility for kind.
func NeedsExecutableForClassification(kind string) bool {
	switch kind {
	case "BAZEL_WORKER", "BAZEL_TEST", "BAZEL_ACTION", "GRADLE_WRAPPER":
		return true
	default:
		return false
	}
}

// ShouldProbeLiveHeapForProcess consolidates JVM probe eligibility with ProcessRuntime.
// Native and unknown-runtime processes never trigger jcmd/jstat probes.
func ShouldProbeLiveHeapForProcess(kind string, rt model.ProcessRuntime, executable string) bool {
	if rt != model.RuntimeJVM {
		return false
	}
	switch kind {
	case "BAZEL_TEST", "BAZEL_WORKER":
		return isJVMExecutable(commandline.ExecutableBase(executable))
	case "GRADLE_DAEMON", "KOTLIN_DAEMON", "KOTLIN_TOOLCHAIN", "TEST_WORKER",
		"GRADLE_WORKER", "UNKNOWN_GRADLE_WORKER", "JAVA_GRADLE_RELATED", "BAZEL_SERVER":
		return true
	default:
		return false
	}
}

func isJVMExecutable(base string) bool {
	return base == "java" || base == "javaw"
}

func isWrapperExecutable(base string) bool {
	switch base {
	case "sh", "bash", "zsh", "dash", "fish", "ksh", "cmd", "powershell", "pwsh",
		"gradlew", "env", "sandbox-exec", "linux-sandbox", "process-wrapper", "test-setup.sh":
		return true
	default:
		return false
	}
}

func isKnownNativeToolExecutable(base string) bool {
	switch base {
	case "swiftc", "swift-frontend", "swift-driver", "swift_worker",
		"clang", "clang++", "g++", "c++", "cc", "ld", "ld-prime", "rustc", "cargo":
		return true
	default:
		return false
	}
}

func hasDirectJVMWorkerOrTestMarker(commandLine string) bool {
	return bazelTestRunner.MatchString(commandLine) ||
		strings.Contains(commandLine, "JavaBuilder_deploy.jar") ||
		strings.Contains(commandLine, "VanillaJavaBuilder") ||
		bazelKotlinMarker.MatchString(commandLine)
}
