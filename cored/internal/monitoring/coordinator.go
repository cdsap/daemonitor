// Package monitoring coordinates collection and durable process observations independently of transport.
package monitoring

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

type SnapshotSource interface {
	Snapshot(context.Context) (model.Snapshot, error)
}
type SnapshotWriter interface {
	InsertSnapshotForHost(string, model.Snapshot) error
	ObserveProcesses(string, int64, []model.Process) error
}

type Result struct {
	Snapshot         model.Snapshot
	PersistenceError error
	WriteDuration    time.Duration
}

type Coordinator struct {
	Source SnapshotSource
	Writer SnapshotWriter
}

// Poll keeps a valid live snapshot available when persistence fails, but reports
// the failure separately so consumers cannot confuse visibility with durability.
func (c Coordinator) Poll(ctx context.Context, hostID string) (Result, error) {
	snapshot, err := c.Source.Snapshot(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("collect processes: %w", err)
	}
	writeStart := time.Now()
	var failures []error
	if err := c.Writer.InsertSnapshotForHost(hostID, snapshot); err != nil {
		failures = append(failures, fmt.Errorf("save snapshot: %w", err))
	}
	if err := c.Writer.ObserveProcesses(hostID, snapshot.SampledAtMs, snapshot.Processes); err != nil {
		failures = append(failures, fmt.Errorf("save process lifecycle: %w", err))
	}
	return Result{Snapshot: snapshot, PersistenceError: errors.Join(failures...), WriteDuration: time.Since(writeStart)}, nil
}
