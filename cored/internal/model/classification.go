package model

import "strings"

// BuildSystem identifies the build system responsible for a monitored process.
type BuildSystem string

const (
	BuildSystemGradle  BuildSystem = "GRADLE"
	BuildSystemBazel   BuildSystem = "BAZEL"
	BuildSystemXcode   BuildSystem = "XCODE"
	BuildSystemAmper   BuildSystem = "AMPER"
	BuildSystemUnknown BuildSystem = "UNKNOWN"
)

// BuildSystemOrder defines the deterministic display order across Desktop, TUI, and CLI.
var BuildSystemOrder = []BuildSystem{
	BuildSystemGradle,
	BuildSystemBazel,
	BuildSystemXcode,
	BuildSystemAmper,
	BuildSystemUnknown,
}

// ProcessRuntime identifies the execution runtime of an observed process.
type ProcessRuntime string

const (
	RuntimeJVM     ProcessRuntime = "JVM"
	RuntimeNative  ProcessRuntime = "NATIVE"
	RuntimeUnknown ProcessRuntime = "UNKNOWN"
)

// Toolchain identifies the compiler or language toolchain associated with a process
// when sufficient classification evidence is available.
type Toolchain string

const (
	ToolchainJava    Toolchain = "JAVA"
	ToolchainKotlin  Toolchain = "KOTLIN"
	ToolchainSwift   Toolchain = "SWIFT"
	ToolchainClang   Toolchain = "CLANG"
	ToolchainCPP     Toolchain = "CPP"
	ToolchainGo      Toolchain = "GO"
	ToolchainRust    Toolchain = "RUST"
	ToolchainUnknown Toolchain = "UNKNOWN"
)

// NormalizeBuildSystem maps raw string input (e.g., JSON, CLI flag, SQL row) to a
// canonical BuildSystem constant, defaulting to BuildSystemUnknown.
func NormalizeBuildSystem(s string) BuildSystem {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case string(BuildSystemGradle):
		return BuildSystemGradle
	case string(BuildSystemBazel):
		return BuildSystemBazel
	case string(BuildSystemXcode):
		return BuildSystemXcode
	case string(BuildSystemAmper), "KOTLIN_TOOLCHAIN", "KOTLIN-TOOLCHAIN":
		return BuildSystemAmper
	case string(BuildSystemUnknown):
		return BuildSystemUnknown
	default:
		return BuildSystemUnknown
	}
}

// ParseBuildSystemFilter parses a user-supplied CLI/API filter value.
// Returns ("", false) when the value is unrecognized.
func ParseBuildSystemFilter(s string) (BuildSystem, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "gradle":
		return BuildSystemGradle, true
	case "bazel":
		return BuildSystemBazel, true
	case "xcode":
		return BuildSystemXcode, true
	case "amper", "kotlin-toolchain", "kotlin_toolchain":
		return BuildSystemAmper, true
	case "unknown", "other":
		return BuildSystemUnknown, true
	default:
		return "", false
	}
}

// NormalizeRuntime maps raw string input to a canonical ProcessRuntime constant.
func NormalizeRuntime(s string) ProcessRuntime {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case string(RuntimeJVM):
		return RuntimeJVM
	case string(RuntimeNative):
		return RuntimeNative
	case string(RuntimeUnknown):
		return RuntimeUnknown
	default:
		return RuntimeUnknown
	}
}

// ParseRuntimeFilter parses a user-supplied CLI/API runtime filter value.
func ParseRuntimeFilter(s string) (ProcessRuntime, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "jvm":
		return RuntimeJVM, true
	case "native":
		return RuntimeNative, true
	case "unknown":
		return RuntimeUnknown, true
	default:
		return "", false
	}
}

// NormalizeToolchain maps raw string input to a canonical Toolchain constant.
func NormalizeToolchain(s string) Toolchain {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case string(ToolchainJava):
		return ToolchainJava
	case string(ToolchainKotlin):
		return ToolchainKotlin
	case string(ToolchainSwift):
		return ToolchainSwift
	case string(ToolchainClang):
		return ToolchainClang
	case string(ToolchainCPP), "C++":
		return ToolchainCPP
	case string(ToolchainGo):
		return ToolchainGo
	case string(ToolchainRust):
		return ToolchainRust
	case string(ToolchainUnknown):
		return ToolchainUnknown
	default:
		return ToolchainUnknown
	}
}

// ParseToolchainFilter parses a user-supplied CLI/API toolchain filter value.
func ParseToolchainFilter(s string) (Toolchain, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "java":
		return ToolchainJava, true
	case "kotlin", "kt":
		return ToolchainKotlin, true
	case "swift":
		return ToolchainSwift, true
	case "clang":
		return ToolchainClang, true
	case "cpp", "c++":
		return ToolchainCPP, true
	case "go", "golang":
		return ToolchainGo, true
	case "rust":
		return ToolchainRust, true
	case "unknown":
		return ToolchainUnknown, true
	default:
		return "", false
	}
}

// FallbackBuildSystem derives a conservative BuildSystem from an existing process type
// when consuming older snapshots or historical rows without explicit attribution.
// Unattributed KOTLIN_DAEMON stays UNKNOWN rather than assuming Gradle.
func FallbackBuildSystem(processType string) BuildSystem {
	switch processType {
	case "GRADLE_DAEMON", "GRADLE_WRAPPER", "TEST_WORKER", "GRADLE_WORKER", "UNKNOWN_GRADLE_WORKER", "JAVA_GRADLE_RELATED":
		return BuildSystemGradle
	case "BAZEL_SERVER", "BAZEL_TEST", "BAZEL_WORKER", "BAZEL_ACTION":
		return BuildSystemBazel
	case "XCODE_BUILD", "XCODE_BUILD_SERVICE", "XCODE_COMPILER", "XCODE_TOOL":
		return BuildSystemXcode
	case "KOTLIN_TOOLCHAIN":
		return BuildSystemAmper
	default:
		return BuildSystemUnknown
	}
}

// FallbackRuntime derives a conservative ProcessRuntime from an existing process type
// when consuming older snapshots or historical rows without explicit runtime classification.
// Ambiguous types (BAZEL_WORKER, BAZEL_TEST, GRADLE_WRAPPER) remain UNKNOWN rather than
// assuming JVM.
func FallbackRuntime(processType string) ProcessRuntime {
	switch processType {
	case "GRADLE_DAEMON", "KOTLIN_DAEMON", "KOTLIN_TOOLCHAIN", "BAZEL_SERVER",
		"TEST_WORKER", "GRADLE_WORKER", "UNKNOWN_GRADLE_WORKER", "JAVA_GRADLE_RELATED":
		return RuntimeJVM
	case "BAZEL_ACTION", "XCODE_BUILD", "XCODE_BUILD_SERVICE", "XCODE_COMPILER", "XCODE_TOOL":
		return RuntimeNative
	default:
		return RuntimeUnknown
	}
}

// FallbackToolchain derives a conservative Toolchain from an existing process type
// when consuming older snapshots or historical rows without explicit toolchain metadata.
func FallbackToolchain(processType string) Toolchain {
	switch processType {
	case "KOTLIN_DAEMON", "KOTLIN_TOOLCHAIN":
		return ToolchainKotlin
	default:
		return ToolchainUnknown
	}
}

// BuildSystemDisplayName returns the user-facing section title for a build system.
func BuildSystemDisplayName(bs BuildSystem) string {
	switch bs {
	case BuildSystemGradle:
		return "Gradle"
	case BuildSystemBazel:
		return "Bazel"
	case BuildSystemXcode:
		return "Xcode"
	case BuildSystemAmper:
		return "Kotlin Toolchain"
	default:
		return "Other / Unknown"
	}
}

// RuntimeDisplayName returns the user-facing label for a process runtime.
func RuntimeDisplayName(rt ProcessRuntime) string {
	switch rt {
	case RuntimeJVM:
		return "JVM"
	case RuntimeNative:
		return "Native"
	default:
		return "Unknown"
	}
}

// ToolchainDisplayName returns the user-facing label for a toolchain.
func ToolchainDisplayName(tc Toolchain) string {
	switch tc {
	case ToolchainJava:
		return "Java"
	case ToolchainKotlin:
		return "Kotlin"
	case ToolchainSwift:
		return "Swift"
	case ToolchainClang:
		return "Clang"
	case ToolchainCPP:
		return "C++"
	case ToolchainGo:
		return "Go"
	case ToolchainRust:
		return "Rust"
	default:
		return "Unknown"
	}
}

// EffectiveBuildSystem returns the explicit BuildSystem or a conservative fallback.
func (p Process) EffectiveBuildSystem() BuildSystem {
	if p.BuildSystem != "" {
		return NormalizeBuildSystem(string(p.BuildSystem))
	}
	return FallbackBuildSystem(p.Type)
}

// EffectiveRuntime returns the explicit Runtime or a conservative fallback.
func (p Process) EffectiveRuntime() ProcessRuntime {
	if p.Runtime != "" {
		return NormalizeRuntime(string(p.Runtime))
	}
	return FallbackRuntime(p.Type)
}

// EffectiveToolchain returns the explicit Toolchain or a conservative fallback.
func (p Process) EffectiveToolchain() Toolchain {
	if p.Toolchain != "" {
		return NormalizeToolchain(string(p.Toolchain))
	}
	return FallbackToolchain(p.Type)
}

// IsJVM reports whether this process is classified as running on a JVM.
func (p Process) IsJVM() bool {
	return p.EffectiveRuntime() == RuntimeJVM
}
