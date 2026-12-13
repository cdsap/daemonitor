package render

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestChannelHistoryAndExportKeepRedaction(t *testing.T) {
	previous := buildinfo.Distribution
	defer func() { buildinfo.Distribution = previous }()
	for _, channel := range []string{"DIRECT", "APP_STORE"} {
		t.Run(channel, func(t *testing.T) {
			buildinfo.Distribution = channel
			st, err := store.Open(filepath.Join(t.TempDir(), "history.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			project := "/Users/private/work/demo"
			cmd := redaction.RedactCommandLine(`xcodebuild -authenticationKeyPath "/Users/private dir/AuthKey.p8" -authenticationKeyID SECRET build`)
			if err := st.InsertSnapshot(model.Snapshot{SampledAtMs: 2000, Processes: []model.Process{{PID: 42, StartTimeMs: 1000, Type: "XCODE_BUILD", CommandLine: cmd, WorkingDirectory: &project, ProjectPath: &project, RSSMemoryMB: 512, Status: "R"}}}); err != nil {
				t.Fatal(err)
			}
			rows, err := st.History(0, 10)
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows=%v err=%v", rows, err)
			}
			if strings.Contains(rows[0].CommandLine, "AuthKey") || strings.Contains(rows[0].CommandLine, "SECRET") {
				t.Fatalf("history leaked: %s", rows[0].CommandLine)
			}
			hist := model.History{Processes: rows}
			SanitizeHistoryForExport(&hist, false)
			data, err := json.Marshal(hist)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"AuthKey", "SECRET", "/Users/private"} {
				if strings.Contains(string(data), secret) {
					t.Fatalf("export leaked %q: %s", secret, data)
				}
			}
			if rows[0].RSSMemoryMB != 512 {
				t.Fatal("lost metrics")
			}
		})
	}
}
