package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
)

func TestHostFreshnessAndUptimeUseTheSnapshotClock(t *testing.T) {
	const coreSample int64 = 1_700_000_000_000
	clientAhead := time.UnixMilli(coreSample + 120_000)
	p := model.Process{
		PID: 7, Type: "XCODE_COMPILER", Name: "swift-frontend", Status: "running",
		StartTimeMs: coreSample - 60_000, SampledAtMs: coreSample,
	}
	m := NewModel(Config{Now: func() time.Time { return clientAhead }, NoColor: true})
	m.width, m.height = 160, 40
	m.applySnapshot(model.Snapshot{SampledAtMs: coreSample, Processes: []model.Process{p}})
	table := m.View().Content
	if !strings.Contains(table, "1m") || strings.Contains(table, "3m") {
		t.Fatalf("table uptime followed the client clock:\n%s", table)
	}

	m.detailsOpen = true
	m.detailProcess = &p
	m.detailHost = telemetry.HostMetrics{
		Scope:               telemetry.ScopeHost,
		SampledAtMs:         coreSample,
		MemoryPressureLevel: telemetry.StringAvailable("normal", coreSample, "host"),
		ThermalState:        telemetry.StringAvailable("nominal", coreSample, "host"),
	}
	header := m.View().Content
	if !strings.Contains(header, "uptime 1m") || strings.Contains(header, "uptime 3m") {
		t.Fatalf("detail uptime followed the client clock:\n%s", header)
	}
	body := strings.Join(detailTelemetry(m, p, 80), "\n")
	if !strings.Contains(body, "fresh ·") || strings.Contains(body, "stale ·") {
		t.Fatalf("fresh host sample rendered stale:\n%s", body)
	}

	m.detailHost.SampledAtMs = coreSample - 61_000
	m.detailHost.MemoryPressureLevel = telemetry.StringAvailable("critical", coreSample-61_000, "host")
	m.detailHost.ThermalState = telemetry.StringAvailable("heavy", coreSample-61_000, "host")
	body = strings.Join(detailTelemetry(m, p, 80), "\n")
	if !strings.Contains(body, "stale ·") || strings.Contains(body, "fresh ·") {
		t.Fatalf("old host sample stayed fresh:\n%s", body)
	}
}
