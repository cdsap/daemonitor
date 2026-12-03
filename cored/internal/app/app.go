// Package app composes the default runtime adapters outside the HTTP transport.
package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/api"
	"github.com/cdsap/daemonitor/cored/internal/bazelprofile"
	"github.com/cdsap/daemonitor/cored/internal/bep"
	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/poll"
	"github.com/cdsap/daemonitor/cored/internal/runtimeconfig"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

// New validates configuration before acquiring resources. On success, Run owns
// the store and collector and closes both even when listening fails.
func New(cfg runtimeconfig.Config) (*api.Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	collector := poll.NewCollector()
	collector.PollInterval = cfg.Cadences.ProcessOS
	collector.Cadences = cfg.Cadences
	collector.Heap.Timeout = cfg.JVMProbeBudget
	bepWatcher := bep.NewWatcher()
	bepWatcher.SkipProcessScan = true
	collector.BazelClientObserved = bepWatcher.ObserveProcess
	// Local/dev assist: absolute JSON BEP paths already emitted by the user,
	// separated by the OS path-list separator (":" on Unix, ";" on Windows).
	// Daemonitor never enables BEP itself. Example:
	// DAEMONITOR_BEP_WATCH=/tmp/bep.json:/tmp/other.json
	if raw := strings.TrimSpace(os.Getenv("DAEMONITOR_BEP_WATCH")); raw != "" {
		sinks := make([]bep.Sink, 0)
		for _, p := range filepath.SplitList(raw) {
			p = strings.TrimSpace(p)
			if p == "" || !filepath.IsAbs(p) {
				continue
			}
			sinks = append(sinks, bep.Sink{Path: filepath.Clean(p), Format: bep.FormatJSON})
		}
		if len(sinks) > 0 {
			bepWatcher.ExtraPaths = func() []bep.Sink { return sinks }
		}
	}

	agg := builds.NewAggregator(st.SamplesAsBuildSamples, nil, builds.DefaultLogSnippetLimit)
	srv, err := api.NewServer(cfg, api.Dependencies{
		Collector: collector,
		Logs:      logs.NewWatcher(cfg.GradleUserHome),
		BazelLogs: logs.NewBazelWatcher(),
		BEP:       bepWatcher,
		Profiles:  bazelprofile.NewWatcher(),
		Store:     st,
		Sessions:  sessions.NewBuildSessionRegistry(st, st),
		Agg:       agg,
	})
	if err != nil {
		collector.Close()
		st.Close()
		return nil, err
	}
	return srv, nil
}
