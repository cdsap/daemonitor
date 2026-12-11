package bep

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverBazelrcSinks(t *testing.T) {
	for _, source := range []string{"workspace", "home"} {
		for _, flag := range []string{"--build_event_json_file", "--build_event_binary_file"} {
			for _, separator := range []string{"=", " "} {
				t.Run(source+flag+separator, func(t *testing.T) {
					workspace, home := t.TempDir(), t.TempDir()
					t.Setenv("HOME", home)
					t.Setenv("USERPROFILE", home)
					writeRCFile(t, filepath.Join(workspace, "MODULE.bazel"), "")
					cwd := filepath.Join(workspace, "sub")
					if err := os.Mkdir(cwd, 0700); err != nil {
						t.Fatal(err)
					}
					path := filepath.Join(cwd, "build events")
					writeRCFile(t, path, "")
					rcDir := workspace
					if source == "home" {
						rcDir = home
					}
					writeRCFile(t, filepath.Join(rcDir, ".bazelrc"), "build "+flag+separator+"'build events' # output\n")
					got := discoverSinks("bazel build //:app", cwd, 42)
					wantFormat := FormatJSON
					if flag == "--build_event_binary_file" {
						wantFormat = FormatBinary
					}
					if len(got) != 1 || got[0].Path != path || got[0].Format != wantFormat || got[0].ClientPID != 42 || got[0].Cwd != cwd {
						t.Fatalf("rc sink = %+v, want %s (%s)", got, path, wantFormat)
					}
				})
			}
		}
	}
}

func writeRCFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestBazelrcDiscoveryBoundaries(t *testing.T) {
	workspace, home, outside := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(workspace, "events")
	writeRCFile(t, path, "")
	writeRCFile(t, filepath.Join(workspace, "imported.rc"), "build --build_event_json_file=events\n")
	for _, tc := range []struct {
		name, command, rc string
		want              int
	}{
		{"build", "bazel build //...", "build --build_event_json_file=events", 1},
		{"test inherits build", "bazelisk test //...", "build --build_event_json_file events", 1},
		{"info", "bazel info --build_event_json_file=events", "build --build_event_json_file=events", 0},
		{"clean", "bazel clean", "clean --build_event_json_file=events", 0},
		{"other section", "bazel build //...", "query --build_event_json_file=events", 0},
		{"inactive config", "bazel build //...", "build:ci --build_event_json_file=events", 0},
		{"import", "bazel build //...", "import imported.rc", 0},
		{"try import", "bazel build //...", "try-import imported.rc", 0},
		{"comment", "bazel build //...", "# build --build_event_json_file=events", 0},
		{"malformed", "bazel build //...", "build --build_event_json_file='events", 0},
		{"ignored rc", "bazel --ignore_all_rc_files build //...", "build --build_event_json_file=events", 0},
		{"disabled workspace rc", "bazel --noworkspace_rc build //...", "build --build_event_json_file=events", 0},
		{"malformed argv", "bazel build 'oops", "build --build_event_json_file=events", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeRCFile(t, filepath.Join(workspace, ".bazelrc"), tc.rc+"\n")
			if got := discoverSinks(tc.command, workspace, 1); len(got) != tc.want {
				t.Fatalf("sinks=%+v want %d", got, tc.want)
			}
		})
	}
	writeRCFile(t, filepath.Join(outside, "events"), "")
	if err := os.Symlink(outside, filepath.Join(workspace, "escape")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	writeRCFile(t, filepath.Join(workspace, ".bazelrc"), "build --build_event_json_file=escape/events\n")
	if got := discoverSinks("bazel build //...", workspace, 1); len(got) != 0 {
		t.Fatalf("symlink escape: %+v", got)
	}
}

func TestBazelrcSinksUseWatcherSafetyChecks(t *testing.T) {
	workspace, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(workspace, "events")
	writeRCFile(t, filepath.Join(workspace, ".bazelrc"), "build --build_event_json_file=events\n")
	body, err := os.ReadFile("testdata/build_success.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	writeRCFile(t, path, string(body))
	sinks := discoverSinks("bazel build //...", workspace, 1)
	if len(sinks) != 1 {
		t.Fatalf("sinks=%+v", sinks)
	}
	w := NewWatcher()
	w.SkipProcessScan = true
	w.observeClient(clientObservation{Sink: sinks[0]})
	rows, err := w.Poll(t.Context())
	if err != nil || len(rows) != 1 || rows[0].BazelDetails == nil {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if err := os.Truncate(path, maxFileBytes+1); err != nil {
		t.Fatal(err)
	}
	budget := int64(maxPollBytes)
	if _, err := w.readFile(&trackedFile{sink: sinks[0]}, &budget); err == nil {
		t.Fatal("oversized rc sink accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := w.readFile(&trackedFile{sink: sinks[0]}, &budget); err == nil {
		t.Fatal("directory rc sink accepted")
	}
}

func TestBazelrcPrecedence(t *testing.T) {
	workspace, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"home", "workspace", "argv"} {
		writeRCFile(t, filepath.Join(workspace, name), "")
	}
	writeRCFile(t, filepath.Join(home, ".bazelrc"), "build --build_event_json_file=home\n")
	writeRCFile(t, filepath.Join(workspace, ".bazelrc"), "build --build_event_json_file=workspace\n")
	for _, tc := range []struct{ command, want string }{
		{"bazel build //...", "home"},
		{"bazel --nohome_rc build //...", "workspace"},
		{"bazel build //... --build_event_json_file=argv", "argv"},
		{"bazel --noworkspace_rc build //...", "home"},
	} {
		got := discoverSinks(tc.command, workspace, 1)
		if len(got) != 1 || got[0].Path != filepath.Join(workspace, tc.want) {
			t.Fatalf("%s: %+v", tc.command, got)
		}
	}
}

func TestBazelrcTracksFutureSinkAndRechecksSymlinks(t *testing.T) {
	workspace, home, outside := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	writeRCFile(t, filepath.Join(workspace, ".bazelrc"), "build --build_event_json_file=out/events\n")
	sinks := discoverSinks("bazel build //...", workspace, 1)
	if len(sinks) != 1 {
		t.Fatalf("future sink not tracked: %+v", sinks)
	}
	writeRCFile(t, filepath.Join(outside, "events"), "")
	if err := os.Symlink(outside, filepath.Join(workspace, "out")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	budget := int64(maxPollBytes)
	if _, err := NewWatcher().readFile(&trackedFile{sink: sinks[0]}, &budget); err == nil {
		t.Fatal("replacement symlink escape accepted")
	}
}
