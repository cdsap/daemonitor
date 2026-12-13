package redaction_test

import (
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/redaction"
)

// Fixtures mirror core/.../RedactorTest.kt
func TestRedactCommandLineParity(t *testing.T) {
	cmd := "gradlew publish -Psigning.password=abc -Dtoken=xyz -PsafeFlag=ok --info"
	out := redaction.RedactCommandLine(cmd)
	if !strings.Contains(out, "-Psigning.password=***") {
		t.Fatalf("missing password mask: %s", out)
	}
	if !strings.Contains(out, "-Dtoken=***") {
		t.Fatalf("missing token mask: %s", out)
	}
	if !strings.Contains(out, "-PsafeFlag=ok") {
		t.Fatalf("safe flag changed: %s", out)
	}
	if !strings.Contains(out, "--info") {
		t.Fatalf("info flag missing: %s", out)
	}
	if strings.Contains(out, "abc") || strings.Contains(out, "xyz") {
		t.Fatalf("secret leaked: %s", out)
	}
}

func TestRedactTokenLongOption(t *testing.T) {
	got := redaction.RedactToken("--repository-password=hunter2")
	if got != "--repository-password=***" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactTokenURLCredentials(t *testing.T) {
	got := redaction.RedactToken("https://user:pw@repo.example.com/path")
	if got != "https://***:***@repo.example.com/path" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactTokenLeavesSafe(t *testing.T) {
	if redaction.RedactToken("clean") != "clean" {
		t.Fatal("clean changed")
	}
	if redaction.RedactToken("-Dfile.encoding=UTF-8") != "-Dfile.encoding=UTF-8" {
		t.Fatal("encoding changed")
	}
}

func TestRedactCommandLineTabs(t *testing.T) {
	out := redaction.RedactCommandLine("java\t-Dapi.token=SECRET\t-jar app.jar")
	if !strings.Contains(out, "-Dapi.token=***") {
		t.Fatalf("missing mask: %s", out)
	}
	if strings.Contains(out, "SECRET") {
		t.Fatalf("secret leaked: %s", out)
	}
}

func TestRedactCommandLineMasksValueFollowingSensitiveOption(t *testing.T) {
	got := redaction.RedactCommandLine("java --password secret --token=inline --safe value")
	if got != "java --password *** --token=*** --safe value" {
		t.Fatalf("redacted command line=%q", got)
	}
}

func TestRedactDoesNotOverRedactKeySubstring(t *testing.T) {
	if redaction.RedactToken("-Dmonkey.count=5") != "-Dmonkey.count=5" {
		t.Fatal("monkey.count over-redacted")
	}
	if redaction.RedactToken("-Dkeystore.path=/x") != "-Dkeystore.path=/x" {
		t.Fatal("keystore.path over-redacted")
	}
	if redaction.RedactToken("-Psigning.key=abc") != "-Psigning.key=***" {
		t.Fatal("signing.key not masked")
	}
}

func TestRedactLogLine(t *testing.T) {
	line := "2026-06-23T10:25:24 [INFO] [Build] running with -Papikey=deadbeef now"
	out := redaction.RedactLogLine(line)
	if !strings.Contains(out, "-Papikey=***") {
		t.Fatalf("missing mask: %s", out)
	}
	if strings.Contains(out, "deadbeef") {
		t.Fatalf("secret leaked: %s", out)
	}
}

// Fixtures mirror RedactorTest.kt.
func TestRedactNestedTokenParity(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"--action_env=GITHUB_TOKEN=alpha", "--action_env=GITHUB_TOKEN=***"},
		{"--repo_env=API_SECRET=beta", "--repo_env=API_SECRET=***"},
		{"--test_env=DB_PASSWORD=gamma", "--test_env=DB_PASSWORD=***"},
		{"--client_env=SECRET_KEY=delta", "--client_env=SECRET_KEY=***"},
		{"--jvmopt=-Dmy.token=epsilon", "--jvmopt=-Dmy.token=***"},
		{"--host_jvmopt=-Dsigning.key=zeta", "--host_jvmopt=-Dsigning.key=***"},
		{"--jvmopt=--host_jvmopt=-Dmy.token=alpha=beta", "--jvmopt=--host_jvmopt=-Dmy.token=***"},
		{"--action_env=PATH=/bin", "--action_env=PATH=/bin"},
		{"--jvmopt=-Dmonkey.count=5", "--jvmopt=-Dmonkey.count=5"},
		{"--host_jvmopt=-Dkeystore.path=/x", "--host_jvmopt=-Dkeystore.path=/x"},
		{"--repo_env=ENDPOINT=https://user:pw@host/path", "--repo_env=ENDPOINT=https://***:***@host/path"},
		{"--safe=GITHUB_TOKEN=example", "--safe=GITHUB_TOKEN=example"},
	} {
		if got := redaction.RedactToken(tt.input); got != tt.want {
			t.Errorf("input %q: got %q, want %q", tt.input, got, tt.want)
		}
		if got := redaction.RedactCommandLine("bazel " + tt.input + " --info"); got != "bazel "+tt.want+" --info" {
			t.Errorf("command input %q: got %q", tt.input, got)
		}
		if got := redaction.RedactLogLine("[INFO] " + tt.input + " done"); got != "[INFO] "+tt.want+" done" {
			t.Errorf("log input %q: got %q", tt.input, got)
		}
	}
}

// Fixtures mirror RedactorTest.kt.
func TestRedactSensitiveOptionParity(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"java --password secret --token=inline --safe value", "java --password *** --token=*** --safe value"},
		{"java\t--token\talpha -Psigning.key beta -Dmy.password gamma --safe ok", "java --token *** -Psigning.key *** -Dmy.password *** --safe ok"},
		{"java --monkey.count 5 --keystore.path /x --token", "java --monkey.count 5 --keystore.path /x --token"},
		{" \t ", " \t "},
	} {
		if got := redaction.RedactCommandLine(tt.input); got != tt.want {
			t.Errorf("input %q: got %q, want %q", tt.input, got, tt.want)
		}
	}
}

// Fixtures mirror RedactorTest.kt.
func TestRedactLogCredentialsParity(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"Authorization: Bearer abc.def_123-xyz", "Authorization: Bearer ***"},
		{"Proxy-Authorization: Basic dXNlcjpwYXNz==", "Proxy-Authorization: Basic ***"},
		{"received bearer\tabc and BASIC xyz== now", "received bearer\t*** and BASIC *** now"},
		{"  SECRET_KEY=alpha\tDB_PASSWORD=beta API_TOKEN=gamma=delta PATH=/bin  ", "  SECRET_KEY=***\tDB_PASSWORD=*** API_TOKEN=*** PATH=/bin  "},
		{"secret_key=alpha monkey=5 keystore=/x", "secret_key=*** monkey=5 keystore=/x"},
		{"Authorization: Bearer", "Authorization: Bearer"},
		{"ordinary log\twith  spacing", "ordinary log\twith  spacing"},
	} {
		if got := redaction.RedactLogLine(tt.input); got != tt.want {
			t.Errorf("input %q: got %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestRedactXcodeAuthFlagsAndBuildSettings(t *testing.T) {
	cmd := "/usr/bin/xcodebuild -workspace App.xcworkspace -scheme App -configuration Debug " +
		"-authenticationKeyPath /Users/dev/AuthKey_ABC.p8 -authenticationKeyID KEY123456 " +
		"-authenticationKeyIssuerID 11111111-2222-3333-4444-555555555555 " +
		"API_TOKEN=supersecret SIGNING_KEY=mykey DEVELOPMENT_TEAM=TEAM123 CONFIGURATION=Debug"
	out := redaction.RedactCommandLine(cmd)
	for _, leaked := range []string{"AuthKey_ABC.p8", "KEY123456", "11111111-2222-3333-4444-555555555555", "supersecret", "mykey"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("xcode secret %q leaked in %q", leaked, out)
		}
	}
	for _, kept := range []string{"-workspace App.xcworkspace", "DEVELOPMENT_TEAM=TEAM123", "CONFIGURATION=Debug", "API_TOKEN=***", "SIGNING_KEY=***"} {
		if !strings.Contains(out, kept) {
			t.Fatalf("expected %q in %q", kept, out)
		}
	}
}

func TestRedactArgsPreservesBoundariesAndMasksWholeValues(t *testing.T) {
	args := []string{"xcodebuild", "API_TOKEN=synthetic\nmultiline", "--password=synthetic\nmultiline", "-authenticationKeyID", "synthetic key value", "-project", "My App.xcodeproj"}
	got := redaction.RedactArgs(args)
	if len(got) != len(args) || got[1] != "API_TOKEN=***" || got[2] != "--password=***" || got[4] != "***" || got[6] != args[6] {
		t.Fatal("argument redaction lost boundaries or failed to mask whole sensitive values")
	}
	if args[1] != "API_TOKEN=synthetic\nmultiline" {
		t.Fatal("redaction changed the executed argv")
	}
}

func TestQuotedAuthenticationPathsAreRedactedInCommandsAndLogs(t *testing.T) {
	input := `xcodebuild -authenticationKeyPath "/Users/private dir/AuthKey.p8" -authenticationKeyID SECRET build`
	for _, out := range []string{redaction.RedactCommandLine(input), redaction.RedactLogLine("[INFO] " + input)} {
		if strings.Contains(out, "private") || strings.Contains(out, "AuthKey") || strings.Contains(out, "SECRET") {
			t.Fatalf("leaked sensitive argument/path: %s", out)
		}
		if !strings.Contains(out, "build") {
			t.Fatal("lost supported command context")
		}
	}
}
