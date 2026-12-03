package poll

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestClassifyProcessMatrix(t *testing.T) {
	cases := []struct {
		name       string
		cmdline    string
		executable string
		owner      OwnershipInfo
		wantType   string
		wantBS     model.BuildSystem
		wantRT     model.ProcessRuntime
		wantTC     model.Toolchain
		wantProbe  bool
	}{
		{
			name:       "gradle daemon",
			cmdline:    "java -Xmx4g -cp gradle-launcher.jar org.gradle.launcher.daemon.bootstrap.GradleDaemon 8.14.3",
			executable: "/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home/bin/java",
			wantType:   "GRADLE_DAEMON",
			wantBS:     model.BuildSystemGradle,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  true,
		},
		{
			name:       "gradle wrapper shell",
			cmdline:    "/bin/sh /Users/dev/proj/gradlew build",
			executable: "/bin/sh",
			wantType:   "GRADLE_WRAPPER",
			wantBS:     model.BuildSystemGradle,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  false,
		},
		{
			name:       "gradle wrapper jvm",
			cmdline:    "java -Xmx64m -Dorg.gradle.appname=gradlew -jar /Users/dev/proj/gradle/wrapper/gradle-wrapper.jar build",
			executable: "/usr/bin/java",
			wantType:   "GRADLE_WRAPPER",
			wantBS:     model.BuildSystemGradle,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  false,
		},
		{
			name:       "gradle test worker",
			cmdline:    "java worker.org.gradle.process.internal.worker.GradleWorkerMain 'Gradle Test Executor 3'",
			executable: "/usr/bin/java",
			wantType:   "TEST_WORKER",
			wantBS:     model.BuildSystemGradle,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  true,
		},
		{
			name:       "gradle worker daemon",
			cmdline:    "java worker.org.gradle.process.internal.worker.GradleWorkerMain 'Gradle Worker Daemon 11'",
			executable: "/usr/bin/java",
			wantType:   "GRADLE_WORKER",
			wantBS:     model.BuildSystemGradle,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  true,
		},
		{
			name:       "kotlin daemon associated with gradle via ancestry",
			cmdline:    "java -cp kotlin-daemon.jar org.jetbrains.kotlin.daemon.KotlinCompileDaemon",
			executable: "/usr/bin/java",
			owner:      OwnershipInfo{HasGradleAncestor: true},
			wantType:   "KOTLIN_DAEMON",
			wantBS:     model.BuildSystemGradle,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "unattributed kotlin daemon stays unknown build system",
			cmdline:    "java -cp kotlin-daemon.jar org.jetbrains.kotlin.daemon.KotlinCompileDaemon",
			executable: "/usr/bin/java",
			wantType:   "KOTLIN_DAEMON",
			wantBS:     model.BuildSystemUnknown,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "kotlin toolchain / amper cli",
			cmdline:    "java -cp /Users/dev/Library/Caches/JetBrains/Kotlin/cli/lib/* org.jetbrains.amper.cli.MainKt build",
			executable: "/usr/bin/java",
			wantType:   "KOTLIN_TOOLCHAIN",
			wantBS:     model.BuildSystemAmper,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "kotlin daemon owned by amper",
			cmdline:    "java -cp kotlin-daemon.jar org.jetbrains.kotlin.daemon.KotlinCompileDaemon",
			executable: "/usr/bin/java",
			owner:      OwnershipInfo{HasAmperAncestor: true},
			wantType:   "KOTLIN_DAEMON",
			wantBS:     model.BuildSystemAmper,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "bazel server",
			cmdline:    "bazel(demo) -jar /var/tmp/_bazel_dev/install/abc/A-server.jar --output_base=/var/tmp/out --product_name=Bazel",
			executable: "/var/tmp/_bazel_dev/install/abc/embedded_tools/jdk/bin/java",
			wantType:   "BAZEL_SERVER",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  true,
		},
		{
			name:       "bazel java worker",
			cmdline:    "external/remotejdk21/bin/java -jar external/rules_java/JavaBuilder_deploy.jar --persistent_worker",
			executable: "/var/tmp/external/remotejdk21/bin/java",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_WORKER",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainJava,
			wantProbe:  true,
		},
		{
			name:       "bazel kotlin worker with kotlin daemon class on argv keeps BAZEL_WORKER precedence",
			cmdline:    "external/remotejdk21/bin/java -cp external/rules_kotlin/kotlin-compiler.jar io.bazel.kotlin.builder.cmd.Build --persistent_worker org.jetbrains.kotlin.daemon.KotlinCompileDaemon",
			executable: "/var/tmp/external/remotejdk21/bin/java",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_WORKER",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "bazel-owned kotlin daemon",
			cmdline:    "java -cp kotlin-daemon.jar org.jetbrains.kotlin.daemon.KotlinCompileDaemon",
			executable: "/usr/bin/java",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "KOTLIN_DAEMON",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "bazel jvm test (generic — does not assume kotlin)",
			cmdline:    "java -Dbazel.test_suite=com.example.AppTest com.google.testing.junit.runner.BazelTestRunner",
			executable: "/usr/bin/java",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_TEST",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  true,
		},
		{
			name:       "bazel kotlin jvm test",
			cmdline:    "java -cp external/rules_kotlin/kt.jar -Dbazel.test_suite=com.example.KtTest com.google.testing.junit.runner.BazelTestRunner",
			executable: "/usr/bin/java",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_TEST",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeJVM,
			wantTC:     model.ToolchainKotlin,
			wantProbe:  true,
		},
		{
			name:       "bazel swift native worker",
			cmdline:    "bazel-out/host/bin/external/rules_swift/tools/worker/worker --persistent_worker",
			executable: "/var/tmp/_bazel/bazel-out/host/bin/external/rules_swift/tools/worker/worker",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_WORKER",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainSwift,
			wantProbe:  false,
		},
		{
			name:       "bazel native test shell wrapper launching java is native",
			cmdline:    "/bin/bash tools/test/test-setup.sh java com.google.testing.junit.runner.BazelTestRunner",
			executable: "/bin/bash",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_TEST",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  false,
		},
		{
			name:       "bazel swiftc compiler under Xcode path stays Bazel via ownership",
			cmdline:    "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swiftc -c Foo.swift",
			executable: "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swiftc",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   TypeXcodeCompiler,
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainSwift,
			wantProbe:  false,
		},
		{
			name:       "xcode build",
			cmdline:    "/usr/bin/xcodebuild -workspace App.xcworkspace -scheme App build",
			executable: "/usr/bin/xcodebuild",
			wantType:   TypeXcodeBuild,
			wantBS:     model.BuildSystemXcode,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  false,
		},
		{
			name:       "xcode build service",
			cmdline:    "/Applications/Xcode.app/Contents/SharedFrameworks/SwiftBuild.framework/PlugIns/SWBBuildService.bundle/Contents/MacOS/SWBBuildService",
			executable: "/Applications/Xcode.app/Contents/SharedFrameworks/SwiftBuild.framework/PlugIns/SWBBuildService.bundle/Contents/MacOS/SWBBuildService",
			wantType:   TypeXcodeBuildService,
			wantBS:     model.BuildSystemXcode,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  false,
		},
		{
			name:       "xcode swift compiler",
			cmdline:    "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-frontend -c App.swift",
			executable: "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-frontend",
			wantType:   TypeXcodeCompiler,
			wantBS:     model.BuildSystemXcode,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainSwift,
			wantProbe:  false,
		},
		{
			name:       "xcode clang compiler",
			cmdline:    "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/clang -x objective-c main.m",
			executable: "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/clang",
			wantType:   TypeXcodeCompiler,
			wantBS:     model.BuildSystemXcode,
			wantRT:     model.RuntimeNative,
			wantTC:     model.ToolchainClang,
			wantProbe:  false,
		},
		{
			name:       "unknown runtime bazel worker without exe or clear marker",
			cmdline:    "/opt/custom_worker --persistent_worker _bazel_workspace",
			executable: "",
			owner:      OwnershipInfo{BazelOwnerPID: 100},
			wantType:   "BAZEL_WORKER",
			wantBS:     model.BuildSystemBazel,
			wantRT:     model.RuntimeUnknown,
			wantTC:     model.ToolchainUnknown,
			wantProbe:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kind := Classify(tc.cmdline)
			if kind != tc.wantType {
				t.Fatalf("Classify() = %q, want %q", kind, tc.wantType)
			}
			cls := ClassifyProcess(kind, tc.cmdline, tc.executable, tc.owner)
			if cls.BuildSystem != tc.wantBS {
				t.Errorf("BuildSystem = %q, want %q", cls.BuildSystem, tc.wantBS)
			}
			if cls.Runtime != tc.wantRT {
				t.Errorf("Runtime = %q, want %q", cls.Runtime, tc.wantRT)
			}
			if cls.Toolchain != tc.wantTC {
				t.Errorf("Toolchain = %q, want %q", cls.Toolchain, tc.wantTC)
			}
			if gotProbe := ShouldProbeLiveHeapForProcess(kind, cls.Runtime, tc.executable); gotProbe != tc.wantProbe {
				t.Errorf("ShouldProbeLiveHeapForProcess() = %v, want %v", gotProbe, tc.wantProbe)
			}
		})
	}
}

func TestAncestryHelpersRespectPIDReuseAndBoundaries(t *testing.T) {
	nodes := map[int32]processNode{
		10: {parent: 1, start: 1000, kind: "GRADLE_DAEMON"},
		11: {parent: 10, start: 1200, kind: "KOTLIN_DAEMON"},
		// PID reuse: parent started AFTER child
		12: {parent: 10, start: 900, kind: "KOTLIN_DAEMON"},
		// Amper root + child
		20: {parent: 1, start: 1000, kind: "KOTLIN_TOOLCHAIN"},
		21: {parent: 20, start: 1100, kind: "KOTLIN_DAEMON"},
		// Bazel server under Gradle wrapper must stop Gradle ancestry walk
		30: {parent: 10, start: 1100, kind: "BAZEL_SERVER"},
		31: {parent: 30, start: 1200, kind: "KOTLIN_DAEMON"},
	}

	if !gradleAnchorAncestor(11, nodes) {
		t.Error("expected PID 11 to have Gradle ancestor")
	}
	if gradleAnchorAncestor(12, nodes) {
		t.Error("expected PID-reused child 12 to reject Gradle ancestor")
	}
	if !amperAnchorAncestor(21, nodes) {
		t.Error("expected PID 21 to have Amper ancestor")
	}
	if gradleAnchorAncestor(31, nodes) {
		t.Error("expected BAZEL_SERVER boundary to stop Gradle ancestor walk for PID 31")
	}
	if bazelOwner(31, nodes) != 30 {
		t.Errorf("expected bazelOwner(31) = 30, got %d", bazelOwner(31, nodes))
	}
}
