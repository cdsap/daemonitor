package bep_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/bep"
)

func TestLooksLikeBazelClient(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"/opt/homebrew/bin/bazel build //:hi", true},
		{"bazelisk test //...", true},
		{"env FOO=1 /usr/bin/bazelisk build //:x", true},
		{`"/opt/Bazel Tools/bazel" build //:hi`, true},
		{`'/opt/Bazel Tools/bazelisk' test //...`, true},
		{`"C:\Program Files\Bazel\bazel.exe" build //:hi`, true},
		{`'C:\Program Files\Bazel\BAZELISK.EXE' test //...`, true},
		{`env FOO=1 "/opt/Bazel  Tools/bazel" build //:hi`, true},
		{"java -jar /x/A-server.jar --product_name=Bazel --workspace_directory=/ws", false},
		{"gradle build", false},
		{"python script.py --build_event_json_file=/tmp/events", false},
		{"echo bazel --build_event_json_file=/tmp/events", false},
		{"sh -c bazel build --build_event_json_file=/tmp/events", false},
		{`"/opt/Other Tools/echo" bazel --build_event_json_file=/tmp/events`, false},
		{`"/opt/Bazel Tools/bazel build //:hi`, false},
		{"", false},
		{" \t\n", false},
		{"env", false},
		{"env FOO=1", false},
	}
	for _, tc := range cases {
		if got := bep.LooksLikeBazelClient(tc.in); got != tc.want {
			t.Fatalf("LooksLikeBazelClient(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseSinksRejectsNonClients(t *testing.T) {
	for _, cmd := range []string{
		"python script.py --build_event_json_file=/tmp/events",
		"echo bazel --build_event_binary_file=/tmp/events",
		"java -jar A-server.jar --build_event_json_file=/tmp/events",
		`echo bazel --build_event_json_file "/tmp/build events.json"`,
		`sh -c bazel build --build_event_binary_file /tmp/events`,
		`"/opt/Other Tools/echo" bazel --build_event_binary_file /tmp/events`,
	} {
		if got := bep.ParseSinksFromArgv(cmd, "/tmp", 1); len(got) != 0 {
			t.Errorf("ParseSinksFromArgv(%q) = %v", cmd, got)
		}
	}
}

func TestParseSinksSpaceSeparatedFlags(t *testing.T) {
	for _, flag := range []struct {
		name   string
		format bep.Format
	}{
		{"--build_event_json_file", bep.FormatJSON},
		{"--build_event_binary_file", bep.FormatBinary},
	} {
		for _, tc := range []struct{ value, cwd, path string }{
			{`/tmp/events`, "", "/tmp/events"},
			{`"/tmp/build events"`, "", "/tmp/build events"},
			{`'out/build events'`, "/tmp/ws", filepath.Join("/tmp/ws", "out/build events")},
			{`events`, "/tmp/ws", filepath.Join("/tmp/ws", "events")},
			{`events`, "", ""},
		} {
			t.Run(flag.name+"/"+tc.value+"/"+tc.cwd, func(t *testing.T) {
				for _, client := range []string{"bazel", `"C:\Program Files\Bazel\bazel.exe"`} {
					for _, separator := range []string{"=", " ", "\t"} {
						cmd := client + " build " + flag.name + separator + tc.value
						got := bep.ParseSinksFromArgv(cmd, tc.cwd, 42)
						var want []bep.Sink
						if tc.path != "" {
							want = []bep.Sink{{Path: tc.path, Format: flag.format, ClientPID: 42, Cwd: tc.cwd}}
						}
						if !slices.Equal(got, want) {
							t.Errorf("ParseSinksFromArgv(%q) = %+v, want %+v", cmd, got, want)
						}
					}
				}
			})
		}
	}
}

func TestParseSinksFromArgv(t *testing.T) {
	cwd := "/tmp/ws"
	cmdline := `bazel build //:hi --build_event_json_file=bep.json --build_event_binary_file="/tmp/out/bep.bin"`
	sinks := bep.ParseSinksFromArgv(cmdline, cwd, 42)
	if len(sinks) != 2 {
		t.Fatalf("sinks=%v", sinks)
	}
	wantJSON := filepath.Join(cwd, "bep.json")
	if sinks[0].Path != wantJSON || sinks[0].Format != bep.FormatJSON || sinks[0].ClientPID != 42 {
		t.Fatalf("json sink=%+v want path %s", sinks[0], wantJSON)
	}
	if sinks[1].Path != "/tmp/out/bep.bin" || sinks[1].Format != bep.FormatBinary {
		t.Fatalf("binary sink=%+v", sinks[1])
	}
}

func TestParseSinksSkipsUnresolvedRelative(t *testing.T) {
	sinks := bep.ParseSinksFromArgv("bazel build --build_event_json_file=rel.json", "", 1)
	if len(sinks) != 0 {
		t.Fatalf("expected skip without cwd, got %v", sinks)
	}
}

func TestBinarySinkPaths(t *testing.T) {
	for _, tc := range []struct{ cmd, cwd, path string }{
		{`bazel test --build_event_binary_file='out/build events.bep'`, "/work/app", filepath.Join("/work/app", "out/build events.bep")},
		{`bazel build --build_event_binary_file=../events.bep`, "/work/app", filepath.Join("/work", "events.bep")},
		{`bazel build --build_event_binary_file=/work/events.bep`, "", "/work/events.bep"},
		{`bazel build --build_event_binary_file=relative.bep`, "", ""},
	} {
		got := bep.ParseSinksFromArgv(tc.cmd, tc.cwd, 42)
		if tc.path == "" {
			if len(got) != 0 {
				t.Fatalf("unresolved: %v", got)
			}
			continue
		}
		if len(got) != 1 || got[0].Path != tc.path || got[0].Format != bep.FormatBinary || got[0].ClientPID != 42 || got[0].Cwd != tc.cwd {
			t.Fatalf("got=%v want path=%q", got, tc.path)
		}
	}
}
