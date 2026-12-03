package api

import (
	"context"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/monitoring"
)

type fixedSnapshot struct{ snapshot model.Snapshot }

func (f *fixedSnapshot) Snapshot(context.Context) (model.Snapshot, error) { return f.snapshot, nil }
func seedSnapshot(s *Server, snapshot model.Snapshot) *fixedSnapshot {
	source := &fixedSnapshot{snapshot: snapshot}
	s.monitor = monitoring.NewService(monitoring.Config{Source: source, Store: s.Store})
	s.monitoringService().Refresh(context.Background())
	return source
}
