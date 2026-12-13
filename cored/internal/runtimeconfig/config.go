// Package runtimeconfig defines configuration shared by composition and transport.
package runtimeconfig

import (
	"errors"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/heap"
	"github.com/cdsap/daemonitor/cored/internal/ipc"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/paths"
)

type Config struct {
	SocketPath     string
	DBPath         string
	Cadences       observe.Cadences
	JVMProbeBudget time.Duration
	Retention      time.Duration
	GradleUserHome string
}

func Default() Config {
	return Config{
		SocketPath:     paths.DefaultSocketPath(),
		DBPath:         paths.DefaultWatcherDBPath(),
		Cadences:       observe.DefaultCadences(),
		JVMProbeBudget: heap.DefaultTimeout,
		Retention:      15 * 24 * time.Hour,
	}
}

// Validate runs before composition acquires storage or collector resources.
func (c Config) Validate() error {
	if c.SocketPath == "" || c.DBPath == "" {
		return errors.New("socket and database paths must be nonempty")
	}
	if err := ipc.ValidateEndpoint(c.SocketPath); err != nil {
		return err
	}
	if c.Cadences.ProcessOS <= 0 || c.Cadences.Host <= 0 || c.Cadences.JVMHeapGC <= 0 || c.Cadences.JVMJITCodeCache <= 0 || c.Cadences.LinuxPSS <= 0 || c.Cadences.ContainerJob <= 0 || c.JVMProbeBudget <= 0 {
		return errors.New("sampling intervals and probe budget must be positive")
	}
	return nil
}
