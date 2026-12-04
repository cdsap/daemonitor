package tui

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/telemetry"
	terminalansi "github.com/charmbracelet/x/ansi"
)

type hostFixtureTransport func(*http.Request) (*http.Response, error)

func (f hostFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHostDetailsFetchPreservesMetadataAndTransitions(t *testing.T) {
	now := time.UnixMilli(100_000)
	p := model.Process{PID: 42, StartTimeMs: 1, Type: "XCODE_COMPILER"}
	c := client.New("unused")
	pressure, thermal, availability := "normal", "nominal", "available"
	calls := 0
	c.HTTP = &http.Client{Transport: hostFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{}`
		if r.URL.Path == "/v1/host" {
			body = fmt.Sprintf(`{"scope":"host","sampled_at_ms":100000,
              "memory_pressure_level":{"availability":%q,"value":%q,"source":"sysctl:kern.memorystatus_vm_pressure_level","sampled_at_ms":100000},
              "thermal_state":{"availability":%q,"value":%q,"source":"notify:thermalpressurelevel","sampled_at_ms":100000}}`, availability, pressure, availability, thermal)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	m := NewModel(Config{Client: c, NoColor: true, Now: func() time.Time { return now }})
	m.detailsOpen, m.detailProcess, m.selectedPID = true, &p, 42
	cmd := m.fetchDetails(p)
	if calls != 0 {
		t.Fatal("fetchDetails performed blocking I/O before command execution")
	}
	for _, values := range [][2]string{{"normal", "nominal"}, {"warn", "moderate"}, {"critical", "heavy"}, {"unknown", "unknown"}, {"critical", "trapping"}, {"critical", "sleeping"}} {
		pressure, thermal = values[0], values[1]
		next, _ := m.Update(cmd())
		m = next.(Model)
		body := strings.Join(detailTelemetry(m, p, 100), "\n")
		for _, want := range []string{pressure, thermal, "host", "fresh", "1970-01-01T00:01:40Z", "sysctl:kern.memorystatus_vm_pressure_level", "notify:thermalpressurelevel"} {
			if !strings.Contains(body, want) {
				t.Fatalf("missing %q in %s", want, body)
			}
		}
	}
	now = now.Add(60*time.Second + time.Millisecond)
	next, _ := m.Update(tickMsg(now))
	m = next.(Model)
	if body := strings.Join(detailTelemetry(m, p, 100), "\n"); !strings.Contains(body, "stale") {
		t.Fatal(body)
	}
	for _, state := range []string{"unsupported", "probe_failed", "not_collected"} {
		availability = state
		next, _ := m.Update(cmd())
		m = next.(Model)
		body := strings.Join(detailTelemetry(m, p, 100), "\n")
		if !strings.Contains(body, state) || strings.Contains(body, "critical") {
			t.Fatalf("availability lost: %s", body)
		}
	}
	m.detailHost = telemetry.HostMetrics{}
	body := strings.Join(detailTelemetry(m, p, 100), "\n")
	for _, want := range []string{"not_collected", "observation unavailable", "source: n/a"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q: %s", want, body)
		}
	}
}

func TestHostDetailsCompactLayoutsAndConstraintScope(t *testing.T) {
	p := model.Process{PID: 42, Type: "XCODE_COMPILER", Resource: telemetry.ResourceMetrics{
		Scope:            telemetry.ScopeLinuxCgroup,
		CPUQuotaCores:    telemetry.RealAvailable(1.5, 1000, "cgroup_v2"),
		MemoryLimitBytes: telemetry.IntUnavailable(telemetry.Unsupported, "cgroup_v2"),
	}}
	m := NewModel(Config{NoColor: true})
	m.detailProcess, m.detailsOpen = &p, true
	m.detailHost = telemetry.HostMetrics{Scope: telemetry.ScopeHost,
		MemoryPressureLevel: telemetry.StringAvailable("critical", 1, "sysctl:kern.memorystatus_vm_pressure_level"),
		ThermalState:        telemetry.StringAvailable("heavy", 1, "notify:thermalpressurelevel"),
	}
	for _, width := range []int{32, 40, 60, 80, 120, 160} {
		lines := hostMetricLines("Memory pressure", m.detailHost.MemoryPressureLevel, 100_000, width)
		if !strings.Contains(lines[0], "critical") {
			t.Fatal(lines)
		}
		for _, line := range lines {
			if terminalansi.StringWidth(line) > width-5 {
				t.Fatalf("width %d: %q", width, line)
			}
		}
		if !strings.Contains(strings.Join(lines, ""), "sysctl:kern.memorystatus_vm_pressure_level") {
			t.Fatal(lines)
		}
		for _, height := range []int{12, 24, 40} {
			next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			m = next.(Model)
			for _, line := range strings.Split(m.View().Content, "\n") {
				if terminalansi.StringWidth(line) > width {
					t.Fatalf("layout %dx%d overflow: %q", width, height, line)
				}
			}
		}
		if width < 40 {
			continue
		}
		// Use a tall viewport to inspect all rendered attribute rows, including
		// provenance split across lines in the narrow pane of wide layouts.
		m.height = 500
		attributeWidth := width
		if width >= 140 {
			attributeWidth = max(28, width/4)
		} else if width >= 120 {
			attributeWidth = max(34, width/3)
		}
		var attributes strings.Builder
		for _, line := range strings.Split(m.View().Content, "\n") {
			attributes.WriteString(strings.Join(strings.Fields(terminalansi.Cut(line, 2, attributeWidth-3)), ""))
		}
		if !strings.Contains(attributes.String(), "sysctl:kern.memorystatus_vm_pressure_level") {
			t.Fatalf("width %d truncated rendered host source: %s", width, attributes.String())
		}
	}
	body := strings.Join(detailTelemetry(m, p, 100), "\n")
	for _, want := range []string{"Constraint scope", "linux_cgroup", "1.5 cores", "unsupported"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q: %s", want, body)
		}
	}
}
