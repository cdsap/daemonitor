package api

import (
	"os"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/monitoring"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/platform"
)

// Composition stays in the adapter until the next wiring layer. All polling and
// ingestion policy lives in monitoring; resources remain owned by Server.Run.
func (s *Server) monitoringService() *monitoring.Service {
	s.monitorOnce.Do(func() {
		if s.monitor != nil {
			return
		}
		hostID := platform.LocalHostID()
		c := monitoring.Config{Store: s.Store, HostID: hostID, Interval: s.interval, HostInterval: s.hostInterval, Retention: s.Retention}
		if s.Collector != nil {
			c.Source = s.Collector
			if s.Collector.HostID != "" {
				c.HostID = s.Collector.HostID
			}
			c.Host = s.Collector.HostMetrics
			c.SetPollInterval = func(d time.Duration) { s.Collector.PollInterval = d }
			c.ObserveWrite = func(d time.Duration) {
				if s.Collector.Observe == nil {
					return
				}
				size := int64(-1)
				if info, err := os.Stat(s.DBPath); err == nil {
					size = info.Size()
				}
				s.Collector.Observe.ObserveStorageWrite(d, size)
			}
		}
		if c.HostInterval <= 0 {
			c.HostInterval = observe.DefaultCadences().Host
		}
		if s.Logs != nil {
			c.Logs = s.Logs
		}
		if s.BazelLogs != nil {
			c.BazelLogs = s.BazelLogs
		}
		c.KotlinLogs = logs.NewKotlinWatcher()
		if s.Profiles != nil {
			c.Profiles = s.Profiles
		}
		if s.BEP != nil {
			c.BEP = s.BEP
		}
		if s.Agg != nil {
			c.Agg = s.Agg
		}
		if s.Sessions != nil {
			c.Sessions = s.Sessions
		}
		s.monitor = monitoring.NewService(c)
	})
	return s.monitor
}
