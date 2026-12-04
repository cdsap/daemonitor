package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestSharedUpgradeFixtures(t *testing.T) {
	for _, name := range []string{"go-1.4.0", "kotlin-1.4.0", "partial", "legacy"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "upgrade.sqlite")
			fixture, err := os.ReadFile("../../../core/src/test/resources/compatibility/" + name + ".sql")
			if err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec(string(fixture))
			closeErr := db.Close()
			if err != nil {
				t.Fatal(err)
			}
			if closeErr != nil {
				t.Fatal(closeErr)
			}
			// Repeated opens must be additive and idempotent, including after a new write.
			for pass := 0; pass < 2; pass++ {
				s, err := store.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				func() {
					defer s.Close()
					rows, err := s.History(0, 10)
					if err != nil || len(rows) != 2+pass {
						t.Fatalf("rows=%+v err=%v", rows, err)
					}
					seen := map[int64]bool{}
					for _, p := range rows {
						seen[p.StartTimeMs] = true
						if p.PID != 42 || p.CommandLine != "java -Dtoken=*** GradleDaemon" || p.HeapAvailable || p.HeapUsedMB != nil || p.JIT != nil || p.Classes != nil {
							t.Fatalf("identity, privacy or availability changed: %+v", p)
						}
						if p.StartTimeMs == 1000 && (p.CPUPercent == nil || *p.CPUPercent != 0 || p.RSSMemoryMB != 128 || p.SampledAtMs != 2000) {
							t.Fatalf("measured zero lost: %+v", p)
						}
						if p.StartTimeMs == 3000 && (p.CPUPercent != nil || p.RSSMemoryMB != 64) {
							t.Fatalf("unavailable value changed: %+v", p)
						}
					}
					if !seen[1000] || !seen[3000] {
						t.Fatalf("PID reuse lost: %+v", rows)
					}
					builds, err := s.ListBuilds(10)
					wantBuilds := 1
					if name == "partial" {
						wantBuilds = 0
					}
					if err != nil || len(builds) != wantBuilds {
						t.Fatalf("builds=%+v err=%v", builds, err)
					}
					if wantBuilds == 1 && (builds[0].BuildID != "upgrade-build" || builds[0].InferredSource != "IDE" || builds[0].LogSnippet != "-Ppassword=***") {
						t.Fatalf("build changed: %+v", builds[0])
					}
					if pass == 0 {
						err = s.InsertSnapshot(model.Snapshot{SampledAtMs: 6000, Processes: []model.Process{{PID: 42, StartTimeMs: 5000, Type: "GRADLE_DAEMON", CommandLine: "java -Dtoken=*** GradleDaemon", Status: "R"}}})
						if err != nil {
							t.Fatal(err)
						}
					}
				}()
			}
		})
	}
}
