package bazelprofile

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/model"
)

const trace = `{"otherData":{"build_id":"build-1","bazel_version":"release 8.0.0","date":"2026-11-23T01:00:00Z","profile_start_ts":1795395600000},"traceEvents":[
 {"cat":"build phase marker","name":"Launch Blaze","ph":"X","ts":-100000,"dur":100000},
 {"cat":"build phase marker","name":"Loading","ph":"X","ts":0,"dur":1000000},
 {"cat":"build phase marker","name":"Analysis","ph":"X","ts":1000000,"dur":2000000},
 {"cat":"build phase marker","name":"Execution","ph":"X","ts":3000000,"dur":3000000},
 {"cat":"critical path component","name":"action","ph":"X","ts":4000000,"dur":1500000},
 {"name":"Memory usage (heap)","ph":"C","ts":0,"args":{"used":42}},
 {"name":"Memory usage (heap)","ph":"C","ts":5000000,"args":{"used":84}}
]}`

func writeProfile(t *testing.T, path, body string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	if _, err := z.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWatcherRecordsPlainBuild(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "command.profile.gz")
	writeProfile(t, path, trace)
	if err := os.WriteFile(filepath.Join(dir, "command.log"), []byte("INFO: Invocation ID: build-1\nINFO: Build completed successfully, 1 total action\n"), 0600); err != nil {
		t.Fatal(err)
	}
	processes := []model.Process{{PID: 42, Type: "BAZEL_SERVER", BazelOutputBase: dir, CommandLine: `java -jar /x/A-server.jar --output_base=/incorrect`, StartTimeMs: 1795395600100}}
	w := NewWatcher()
	if got := w.Poll(t.Context(), processes); len(got) != 0 {
		t.Fatal("unexpected synchronous result", got)
	}
	var got []builds.Build
	deadline := time.Now().Add(3 * time.Second)
	for len(got) == 0 && time.Now().Before(deadline) {
		got = w.Poll(t.Context(), processes)
		time.Sleep(time.Millisecond)
	}
	if len(got) != 1 {
		t.Fatalf("builds=%+v", got)
	}
	b := got[0]
	if b.BuildID != "build-1" || b.DaemonPID != 42 || b.Tool != builds.ToolBazel || b.InferredSource != builds.SourceProfile || b.FinalStatus != builds.StatusSuccess {
		t.Fatalf("build=%+v", b)
	}
	if b.DurationSeconds == nil || *b.DurationSeconds != 6.1 {
		t.Fatalf("duration=%v", b.DurationSeconds)
	}
	if b.BazelProfile == nil || b.BazelProfile.PhaseSeconds["Loading"] != 1 || b.BazelProfile.PhaseSeconds["Analysis"] != 2 || b.BazelProfile.PhaseSeconds["Execution"] != 3 || b.BazelProfile.CriticalPathSeconds != 1.5 || b.BazelProfile.PeakCounters["Memory usage (heap)/used"] != 84 {
		t.Fatalf("metrics=%+v", b.BazelProfile)
	}
	for i := 0; i < 10; i++ {
		if got := w.Poll(t.Context(), processes); len(got) != 0 {
			t.Fatal("duplicate", got)
		}
	}
}

func TestWatcherKeepsCompletedProfilesReplacedBeforeNextPoll(t *testing.T) {
	for _, servers := range []int{1, 2} {
		t.Run(fmt.Sprintf("servers=%d", servers), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var processes []model.Process
				for i := 0; i < servers; i++ {
					dir := t.TempDir()
					id := fmt.Sprintf("first-%d", i)
					writeProfile(t, filepath.Join(dir, "command.profile.gz"), strings.ReplaceAll(trace, "build-1", id))
					processes = append(processes, model.Process{PID: int32(i + 1), Type: "BAZEL_SERVER", BazelOutputBase: dir})
				}
				w := NewWatcher()
				w.Poll(t.Context(), processes)
				// Let parsing finish without another collector poll.
				synctest.Wait()
				for i, p := range processes {
					path := filepath.Join(p.BazelOutputBase, "command.profile.gz")
					replacement := path + ".new"
					writeProfile(t, replacement, strings.ReplaceAll(trace, "build-1", fmt.Sprintf("next-%d", i)))
					if err := os.Rename(replacement, path); err != nil {
						t.Fatal(err)
					}
				}
				got := w.Poll(t.Context(), processes)
				if len(got) != servers {
					t.Fatalf("completed profiles lost before next poll: got=%+v want=%d", got, servers)
				}
				check := func(got []builds.Build, prefix string) {
					t.Helper()
					seen := map[string]bool{}
					for _, b := range got {
						want := fmt.Sprintf("%s-%d", prefix, b.DaemonPID-1)
						if b.BuildID != want || seen[b.BuildID] {
							t.Fatalf("unexpected build: %+v", b)
						}
						seen[b.BuildID] = true
					}
				}
				check(got, "first")
				synctest.Wait()
				got = w.Poll(t.Context(), processes)
				if len(got) != servers {
					t.Fatalf("replacement profiles lost: got=%+v want=%d", got, servers)
				}
				check(got, "next")
				synctest.Wait()
				if got := w.Poll(t.Context(), processes); len(got) != 0 {
					t.Fatalf("duplicate builds: %+v", got)
				}
			})
		})
	}
}

func TestWatcherRejectsChangedProfileInFlightAndRetriesReplacement(t *testing.T) {
	for _, rename := range []bool{false, true} {
		t.Run(fmt.Sprintf("rename=%t", rename), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "command.profile.gz")
				writeProfile(t, path, trace)
				processes := []model.Process{{PID: 42, Type: "BAZEL_SERVER", BazelOutputBase: dir}}
				w := NewWatcher()
				release := make(chan struct{})
				reads := 0
				w.read = func(path string) (builds.Build, error) {
					b, err := readProfile(path)
					reads++
					if reads == 1 {
						<-release
					}
					return b, err
				}
				w.Poll(t.Context(), processes)
				synctest.Wait()
				if reads != 1 {
					t.Fatalf("profile was not read immediately: reads=%d", reads)
				}
				replacement := path
				if rename {
					replacement += ".new"
				}
				writeProfile(t, replacement, strings.ReplaceAll(trace, "build-1", "replacement-build"))
				if rename {
					if err := os.Rename(replacement, path); err != nil {
						t.Fatal(err)
					}
				}
				if got := w.Poll(t.Context(), processes); len(got) != 0 {
					t.Fatalf("in-flight profile emitted: %+v", got)
				}
				close(release)
				synctest.Wait()
				if got := w.Poll(t.Context(), processes); len(got) != 0 {
					t.Fatalf("stale parse emitted: %+v", got)
				}
				synctest.Wait()
				got := w.Poll(t.Context(), processes)
				if len(got) != 1 || got[0].BuildID != "replacement-build" {
					t.Fatalf("replacement not eligible: %+v", got)
				}
				synctest.Wait()
				if got := w.Poll(t.Context(), processes); len(got) != 0 || reads != 2 {
					t.Fatalf("duplicate parse: builds=%+v reads=%d", got, reads)
				}
			})
		})
	}
}

func TestInstantPhaseMarkers(t *testing.T) {
	body := `{"otherData":{"build_id":"instant","date":"2026-11-23T01:00:00Z"},"traceEvents":[
 {"cat":"build phase marker","name":"Build artifacts","ph":"i","ts":3000000},
 {"cat":"build phase marker","name":"Load packages","ph":"i","ts":0},
 {"cat":"build phase marker","name":"Analyze dependencies","ph":"i","ts":1000000},
 {"cat":"build phase marker","name":"Complete build","ph":"i","ts":6000000}]}`
	b, err := parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if b.BazelProfile.PhaseSeconds["Loading"] != 1 || b.BazelProfile.PhaseSeconds["Analysis"] != 2 || b.BazelProfile.PhaseSeconds["Execution"] != 3 {
		t.Fatalf("phases=%+v", b.BazelProfile.PhaseSeconds)
	}
}

func TestWatcherLargeCommandLog(t *testing.T) {
	for _, tc := range []struct {
		name, tail, snippet string
		status              builds.FinalStatus
	}{
		{"success", "INFO: Invocation ID: build-1\nINFO: Build completed successfully\n", "", builds.StatusSuccess},
		{"failure", "INFO: Invocation ID: other\nERROR: unrelated failure\nINFO: Invocation ID: build-1\nERROR: compile failed --token=example-secret\nINFO: Build did NOT complete successfully\n", "ERROR: compile failed --token=***", builds.StatusFailed},
		{"test failure", "INFO: Invocation ID: build-1\n//test:example FAILED\nINFO: Build completed, 1 test FAILED, 2 total actions\n", "//test:example FAILED", builds.StatusFailed},
		{"other invocation", "INFO: Invocation ID: other\nERROR: unrelated failure\nINFO: Build did NOT complete successfully\n", "", builds.StatusCompletedNoOutcome},
		{"new invocation", "INFO: Invocation ID: build-1\nERROR: old failure\nINFO: Build did NOT complete successfully\nINFO: Invocation ID: other\nERROR: unrelated failure\nINFO: Build completed successfully\n", "", builds.StatusCompletedNoOutcome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeProfile(t, filepath.Join(dir, "command.profile.gz"), trace)
			body := "INFO: Invocation ID: old\nERROR: unrelated failure\n" + strings.Repeat("old output\n", 110000) + tc.tail
			if len(body) <= 1024*1024 {
				t.Fatal("fixture must exceed 1 MiB")
			}
			if err := os.WriteFile(filepath.Join(dir, "command.log"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			w := NewWatcher()
			processes := []model.Process{{PID: 42, Type: "BAZEL_SERVER", BazelOutputBase: dir}}
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				if got := w.Poll(t.Context(), processes); len(got) > 0 {
					b := got[0]
					if b.FinalStatus != tc.status {
						t.Fatalf("status=%s want=%s", b.FinalStatus, tc.status)
					}
					if tc.snippet == "" && b.LogSnippet != "" || tc.snippet != "" && !strings.Contains(b.LogSnippet, tc.snippet) {
						t.Fatalf("snippet=%q want containing %q", b.LogSnippet, tc.snippet)
					}
					if strings.Contains(b.LogSnippet, "example-secret") || strings.Contains(b.LogSnippet, "unrelated failure") {
						t.Fatalf("unsafe snippet=%q", b.LogSnippet)
					}
					return
				}
				time.Sleep(time.Millisecond)
			}
			t.Fatal("profile build not ingested")
		})
	}
}

func TestCompletionStatus(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       builds.FinalStatus
	}{
		{"success", "INFO: Invocation ID: build-1\nINFO: Build completed successfully, 1 total action", builds.StatusSuccess},
		{"failure", "INFO: Invocation ID: build-1\nINFO: Build did NOT complete successfully", builds.StatusFailed},
		{"unknown", "INFO: Invocation ID: build-1\nINFO: Elapsed time: 1s", builds.StatusCompletedNoOutcome},
		{"stale", "INFO: Invocation ID: other\nINFO: Build completed successfully", builds.StatusCompletedNoOutcome},
		{"unidentified", "INFO: Build completed successfully", builds.StatusCompletedNoOutcome},
		{"test failure", "INFO: Invocation ID: build-1\nINFO: Build completed, 1 test FAILED, 2 total actions", builds.StatusFailed},
		{"new invocation", "INFO: Invocation ID: build-1\nINFO: Build completed successfully\nINFO: Invocation ID: other", builds.StatusCompletedNoOutcome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "command.log")
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			if got, _ := completionOutcome(path, "build-1"); got != tc.want {
				t.Fatalf("got=%s want=%s", got, tc.want)
			}
		})
	}
}

func TestCompletionOutcomeTailBoundary(t *testing.T) {
	invocation := "INFO: Invocation ID: build-1\n"
	failure := "INFO: Build did NOT complete successfully\n"
	for _, tc := range []struct {
		name, body string
		want       builds.FinalStatus
	}{
		{"line boundary", strings.Repeat("old\n", 100000) + invocation + strings.Repeat("\n", maxLogTailBytes-len(invocation)-len(failure)) + failure, builds.StatusFailed},
		{"partial invocation", strings.Repeat("x", maxLogTailBytes) + invocation + strings.Repeat("\n", maxLogTailBytes-len("Invocation ID: build-1\n")-len(failure)) + failure, builds.StatusCompletedNoOutcome},
		{"invocation outside tail", invocation + strings.Repeat("output\n", 100000) + failure, builds.StatusCompletedNoOutcome},
		{"partial secret line", "--token=" + strings.Repeat("s", maxLogTailBytes) + "\n" + invocation + "ERROR: compilation failed\n" + failure, builds.StatusFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "command.log")
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			status, snippet := completionOutcome(path, "build-1")
			if status != tc.want {
				t.Fatalf("status=%s want=%s", status, tc.want)
			}
			if tc.want == builds.StatusCompletedNoOutcome && snippet != "" || strings.Contains(snippet, "ssss") {
				t.Fatalf("unsafe snippet=%q", snippet)
			}
		})
	}
}

func TestCompletionOutcomeBoundsSnippet(t *testing.T) {
	for _, line := range []string{"ERROR: failed\n", "ERROR: " + strings.Repeat("x", 1000) + "\n"} {
		path := filepath.Join(t.TempDir(), "command.log")
		body := "INFO: Invocation ID: build-1\n" + strings.Repeat(line, 200) + "INFO: Build did NOT complete successfully\n"
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		status, snippet := completionOutcome(path, "build-1")
		if status != builds.StatusFailed || !strings.Contains(snippet, "Build did NOT complete successfully") {
			t.Fatalf("status=%s snippet=%q", status, snippet)
		}
		if len(snippet) > builds.DefaultLogSnippetLimit.Chars || len(strings.Split(snippet, "\n")) > builds.DefaultLogSnippetLimit.Lines {
			t.Fatalf("snippet exceeds bounds: chars=%d lines=%d", len(snippet), len(strings.Split(snippet, "\n")))
		}
	}
}

func TestInvalidProfiles(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"truncated JSON", trace[:len(trace)-4]},
		{"missing id", `{"otherData":{"date":"2026-11-23T01:00:00Z"},"traceEvents":[]}`},
		{"missing timing", `{"otherData":{"build_id":"id"},"traceEvents":[]}`},
		{"oversized decompressed", strings.Replace(trace, `"otherData":`, `"padding":"`+strings.Repeat("x", maxProfileBytes)+`","otherData":`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "command.profile.gz")
			writeProfile(t, path, tc.body)
			if _, err := readProfile(path); err == nil {
				t.Fatal("invalid profile accepted")
			}
		})
	}
	t.Run("truncated gzip", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "command.profile.gz")
		writeProfile(t, path, trace)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data[:len(data)-5], 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readProfile(path); err == nil {
			t.Fatal("truncated gzip accepted")
		}
	})
	t.Run("oversized compressed", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "command.profile.gz")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(maxProfileBytes + 1); err != nil {
			t.Fatal(err)
		}
		f.Close()
		if _, err := readProfile(path); err == nil {
			t.Fatal("oversized profile accepted")
		}
	})
}

func TestWatcherMissingDisabledAndChanging(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "command.profile.gz")
		p := []model.Process{{PID: 42, Type: "BAZEL_SERVER", BazelOutputBase: dir}}
		w := NewWatcher()
		if got := w.Poll(t.Context(), p); len(got) != 0 {
			t.Fatal(got)
		}
		writeProfile(t, path, trace[:len(trace)-4])
		w.Poll(t.Context(), p)
		synctest.Wait()
		if got := w.Poll(t.Context(), p); len(got) != 0 {
			t.Fatal("incomplete JSON emitted", got)
		}
		writeProfile(t, path, trace)
		w.Poll(t.Context(), p)
		synctest.Wait()
		got := w.Poll(t.Context(), p)
		if len(got) != 1 || got[0].FinalStatus != builds.StatusCompletedNoOutcome {
			t.Fatal("completed replacement not ingested", got)
		}
	})
}

func TestWatcherIgnoresOtherProcessesAndMissingOutputBase(t *testing.T) {
	w := NewWatcher()
	p := []model.Process{{PID: 1, Type: "BAZEL_SERVER", CommandLine: "java -jar A-server.jar"}, {PID: 2, Type: "GRADLE_DAEMON", CommandLine: "java --output_base=/tmp"}}
	w.Poll(t.Context(), p)
	if len(w.files) != 0 {
		t.Fatal(w.files)
	}
}

func TestWatcherRecoversFromTruncatedProfileAndLateCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "command.profile.gz")
		writeProfile(t, path, trace)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Keep all JSON but remove part of the gzip footer.
		if err := os.WriteFile(path, data[:len(data)-5], 0600); err != nil {
			t.Fatal(err)
		}
		p := []model.Process{{PID: 42, Type: "BAZEL_SERVER", BazelOutputBase: dir}}
		w := NewWatcher()
		w.Poll(t.Context(), p)
		synctest.Wait()
		if got := w.Poll(t.Context(), p); len(got) != 0 {
			t.Fatal("truncated profile emitted", got)
		}
		if w.files[path].pending != nil {
			t.Fatal("invalid profile blocked watcher")
		}
		writeProfile(t, path, trace)
		w.Poll(t.Context(), p)
		synctest.Wait()
		got := w.Poll(t.Context(), p)
		if len(got) != 1 || got[0].FinalStatus != builds.StatusCompletedNoOutcome {
			t.Fatalf("replacement=%+v", got)
		}
		if err := os.WriteFile(filepath.Join(dir, "command.log"), []byte("INFO: Invocation ID: build-1\nERROR: Build did NOT complete successfully\n"), 0600); err != nil {
			t.Fatal(err)
		}
		w.Poll(t.Context(), p)
		synctest.Wait()
		got = w.Poll(t.Context(), p)
		if len(got) != 1 || got[0].FinalStatus != builds.StatusFailed {
			t.Fatalf("late outcome=%+v", got)
		}
	})
}

// Assert the JSON contract so retained summaries cannot silently lose timing.
func TestPhaseIntervalHistoryContract(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []map[string]any
	}{
		{"complete events with launch offset", trace, []map[string]any{
			{"name": "Launch Blaze", "start_time_ms": float64(1795395599900), "end_time_ms": float64(1795395600000)},
			{"name": "Loading", "start_time_ms": float64(1795395600000), "end_time_ms": float64(1795395601000)},
			{"name": "Analysis", "start_time_ms": float64(1795395601000), "end_time_ms": float64(1795395603000)},
			{"name": "Execution", "start_time_ms": float64(1795395603000), "end_time_ms": float64(1795395606000)},
		}},
		{"instant markers sorted and combined label retained", `{"otherData":{"build_id":"instant","profile_start_ts":10000},"traceEvents":[
   {"cat":"build phase marker","name":"Execution","ph":"i","ts":2000000},
   {"cat":"build phase marker","name":"Load and analyze packages","ph":"i","ts":0},
   {"cat":"build phase marker","name":"Complete build","ph":"i","ts":3000000}]}`, []map[string]any{
			{"name": "Load and analyze packages", "start_time_ms": float64(10000), "end_time_ms": float64(12000)},
			{"name": "Execution", "start_time_ms": float64(12000), "end_time_ms": float64(13000)},
			{"name": "Complete build", "start_time_ms": float64(13000), "end_time_ms": float64(13000)},
		}},

		{"repeated names and submillisecond offsets", `{"otherData":{"build_id":"repeated","profile_start_ts":10000},"traceEvents":[
   {"cat":"build phase marker","name":"Execution","ph":"X","ts":2000,"dur":1000},
   {"cat":"build phase marker","name":"Load packages","ph":"X","ts":-500,"dur":500},
   {"cat":"build phase marker","name":"Execution","ph":"X","ts":0,"dur":1000}]}`, []map[string]any{
			{"name": "Loading", "start_time_ms": float64(9999), "end_time_ms": float64(10000)},
			{"name": "Execution", "start_time_ms": float64(10000), "end_time_ms": float64(10001)},
			{"name": "Execution", "start_time_ms": float64(10002), "end_time_ms": float64(10003)},
		}},
		{"no markers", `{"otherData":{"build_id":"no-markers","profile_start_ts":10000},"traceEvents":[{"cat":"action","ph":"X","ts":0,"dur":1000000}]}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := parse([]byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(b.BazelProfile)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Intervals []map[string]any `json:"phase_intervals"`
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Intervals, tc.want) {
				t.Fatalf("intervals=%v want=%v", got.Intervals, tc.want)
			}
		})
	}
}
