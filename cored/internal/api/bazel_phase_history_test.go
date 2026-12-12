package api

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/cdsap/daemonitor/cored/internal/bazelprofile"
	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestBazelPhaseHistoryJoin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "history.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		srv := &Server{Store: st}
		const host = "phase-host"
		servers := []model.Process{
			{PID: 42, StartTimeMs: 1000, Type: "BAZEL_SERVER", BazelOutputBase: t.TempDir()},
			{PID: 84, StartTimeMs: 2000, Type: "BAZEL_SERVER", BazelOutputBase: t.TempDir()},
		}
		// Only server RSS is available, including an older incarnation of PID 42.
		for _, sample := range []struct {
			ts         int64
			pid        int32
			start, rss int64
		}{
			{10500, 42, 1000, 100}, {11500, 42, 1000, 110}, {11500, 84, 2000, 200},
			{12500, 42, 1000, 120}, {12500, 84, 2000, 210}, {15500, 42, 1000, 140},
			{18000, 42, 1000, 180}, {11500, 42, 100, 9000},
		} {
			if err := st.InsertSnapshotForHost(host, model.Snapshot{SampledAtMs: sample.ts, Processes: []model.Process{
				{PID: sample.pid, StartTimeMs: sample.start, Type: "BAZEL_SERVER", RSSMemoryMB: sample.rss, Status: "RUNNING"},
			}}); err != nil {
				t.Fatal(err)
			}
		}
		watcher := bazelprofile.NewWatcher()
		writeTrace := func(server int, id string, start int64) {
			t.Helper()
			f, err := os.Create(filepath.Join(servers[server].BazelOutputBase, "command.profile.gz"))
			if err != nil {
				t.Fatal(err)
			}
			z := gzip.NewWriter(f)
			_, err = fmt.Fprintf(z, `{"otherData":{"build_id":%q,"profile_start_ts":%d},"traceEvents":[
    {"cat":"build phase marker","name":"Loading","ph":"X","ts":0,"dur":1000000},
    {"cat":"build phase marker","name":"Execution","ph":"X","ts":1000000,"dur":1000000}]}`, id, start)
			if err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}
		ingest := func(want int) {
			t.Helper()
			got := watcher.Poll(t.Context(), servers)
			synctest.Wait()
			got = append(got, watcher.Poll(t.Context(), servers)...)
			if len(got) != want {
				t.Fatalf("builds=%+v want %d", got, want)
			}
			for _, b := range got {
				srv.monitoringService().PersistBazelBuildWithContext(b, servers, host)
			}
		}
		// Two output bases overlap; the next invocation reuses the warm server.
		writeTrace(0, "a-first", 10000)
		writeTrace(1, "b-overlap", 11000)
		ingest(2)
		writeTrace(0, "a-warm", 14000)
		ingest(1)
		writeTrace(0, "a-no-samples", 20000)
		ingest(1)
		end := int64(19000)
		srv.monitoringService().PersistBazelBuildWithContext(builds.Build{
			BuildID: "a-no-phases", DaemonPID: 42, StartTimeMs: 17000, EndTimeMs: &end,
			Tool: builds.ToolBazel, InferredSource: builds.SourceBEP, FinalStatus: builds.StatusSuccess,
		}, servers, host)

		rec := httptest.NewRecorder()
		srv.handleBuilds(rec, httptest.NewRequest("GET", "/v1/builds?tool=BAZEL", nil))
		if rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
		var result struct {
			Builds []builds.Build `json:"builds"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Builds) != 5 {
			t.Fatalf("builds=%+v", result.Builds)
		}
		expected := map[string]int64{"a-first": 110, "b-overlap": 210, "a-warm": 140}
		for _, b := range result.Builds {
			if b.BuildID == "a-no-samples" {
				if b.BazelProfile == nil || len(b.BazelProfile.PhaseIntervals) != 2 || len(b.WindowSummaries) != 0 || b.PeakMemoryMB != nil {
					t.Fatalf("missing samples must preserve phases: %+v", b)
				}
				continue
			}
			if len(b.WindowSummaries) != 1 {
				t.Fatalf("server-only summary: %+v", b)
			}
			ref := b.WindowSummaries[0]
			if ref.HostID != host || ref.PID != b.DaemonPID || ref.ProcessType != "BAZEL_SERVER" {
				t.Fatalf("reference=%+v", ref)
			}
			history := httptest.NewRecorder()
			srv.handleHistory(history, httptest.NewRequest("GET", fmt.Sprintf("/v1/processes/history?pid=%d&start_time_ms=%d&since_ms=%d&type=BAZEL_SERVER&limit=5000", ref.PID, ref.StartTimeMs, b.StartTimeMs), nil))
			if history.Code != 200 {
				t.Fatal(history.Body.String())
			}
			var samples model.History
			if err := json.Unmarshal(history.Body.Bytes(), &samples); err != nil {
				t.Fatal(err)
			}
			if b.BuildID == "a-no-phases" {
				if b.BazelProfile != nil || b.PeakMemoryMB == nil || *b.PeakMemoryMB != 180 || len(samples.Processes) == 0 {
					t.Fatalf("missing phases must preserve samples: %+v", b)
				}
				continue
			}
			if b.BazelProfile == nil || len(b.BazelProfile.PhaseIntervals) != 2 {
				t.Fatalf("profile=%+v", b.BazelProfile)
			}
			phase := b.BazelProfile.PhaseIntervals[1]
			if phase.Name != "Execution" || phase.StartTimeMs != b.StartTimeMs+1000 || phase.EndTimeMs != *b.EndTimeMs {
				t.Fatalf("phase=%+v build=%+v", phase, b)
			}
			var joined []int64
			for _, sample := range samples.Processes {
				if sample.PID != int32(ref.PID) || sample.StartTimeMs != ref.StartTimeMs {
					t.Fatalf("wrong incarnation: %+v", sample)
				}
				if sample.SampledAtMs >= phase.StartTimeMs && sample.SampledAtMs < phase.EndTimeMs {
					joined = append(joined, sample.RSSMemoryMB)
				}
			}
			if len(joined) != 1 || joined[0] != expected[b.BuildID] {
				t.Fatalf("%s joined RSS=%v want=%d", b.BuildID, joined, expected[b.BuildID])
			}
		}
	})
}
