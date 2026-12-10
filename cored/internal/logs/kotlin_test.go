package logs

import (
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

func TestParseKotlinLineReadsCompileBoundaries(t *testing.T) {
	start, ok := ParseKotlinLine("2026-12-09 10:00:00.000 [compiler] INFO: Starting compilation with args: -module-name app")
	if !ok || start.Kind != KotlinCompileStart {
		t.Fatalf("start=%+v ok=%v", start, ok)
	}
	want := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local).UnixMilli()
	if start.TimestampMs != want {
		t.Fatalf("start ms=%d want %d", start.TimestampMs, want)
	}
	done, ok := ParseKotlinLine("2026-12-09 10:00:02.500 [compiler] INFO: Done with result 0")
	if !ok || done.Kind != KotlinCompileDone || done.Result == nil || *done.Result != 0 {
		t.Fatalf("done=%+v ok=%v", done, ok)
	}
	failed, ok := ParseKotlinLine("2026-12-09 10:00:03.000 [compiler] INFO: Done with result 2")
	if !ok || failed.Result == nil || *failed.Result != 2 {
		t.Fatalf("failed=%+v", failed)
	}
	if _, ok := ParseKotlinLine("2026-06-24T14:42:12.464-0700 [INFO] [daemon] Marking the daemon as busy"); ok {
		t.Fatal("gradle line parsed as kotlin")
	}
	if _, ok := ParseKotlinLine("2026-12-09 10:00:03.000 [compiler] INFO: Done with result OK"); ok {
		t.Fatal("non-integer result parsed")
	}
}

func TestKotlinDaemonLogPathQuotes(t *testing.T) {
	plain, ok := KotlinDaemonLogPath("java -Dkotlin.daemon.log.path=/tmp/kd.log KotlinCompileDaemon")
	if !ok || plain != "/tmp/kd.log" {
		t.Fatalf("plain=%q ok=%v", plain, ok)
	}
	quoted, ok := KotlinDaemonLogPath(`java -Dkotlin.daemon.log.path="/tmp/my log.log" KotlinCompileDaemon`)
	if !ok || quoted != "/tmp/my log.log" {
		t.Fatalf("quoted=%q", quoted)
	}
	if _, ok := KotlinDaemonLogPath("java KotlinCompileDaemon"); ok {
		t.Fatal("missing property matched")
	}
}

func TestAssignKotlinDaemonLogsSkipsSharedAndUnnamed(t *testing.T) {
	procs := []model.Process{
		{PID: 1, Type: "KOTLIN_DAEMON", CommandLine: "java -Dkotlin.daemon.log.path=/logs/one.log KotlinCompileDaemon"},
		{PID: 2, Type: "KOTLIN_DAEMON", CommandLine: "java -Dkotlin.daemon.log.path=/logs KotlinCompileDaemon"},
		{PID: 3, Type: "KOTLIN_DAEMON", CommandLine: "java -Dkotlin.daemon.log.path=/logs KotlinCompileDaemon"},
		{PID: 4, Type: "KOTLIN_DAEMON", CommandLine: "java KotlinCompileDaemon"},
		{PID: 5, Type: "GRADLE_DAEMON", CommandLine: "java -Dkotlin.daemon.log.path=/logs/gradle.log GradleDaemon"},
	}
	got := AssignKotlinDaemonLogs(procs, func(path string) KotlinPathInfo {
		switch path {
		case "/logs/one.log":
			return KotlinPathInfo{Kind: KotlinPathFile}
		case "/logs":
			return KotlinPathInfo{Kind: KotlinPathDir, Files: []string{"/logs/kotlin-daemon.1.log", "/logs/other.txt"}}
		default:
			return KotlinPathInfo{}
		}
	})
	if len(got) != 1 || len(got[1]) != 1 || got[1][0] != "/logs/one.log" {
		t.Fatalf("assignment=%v", got)
	}
}
