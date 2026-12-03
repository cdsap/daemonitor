package render

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/logs"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/sessions"
)

// SanitizeSnapshotForExport keeps exports useful while avoiding full local
// paths unless the caller explicitly opts in.
func SanitizeSnapshotForExport(snap *model.Snapshot, includeProjectPath bool) {
	if snap == nil || includeProjectPath {
		return
	}
	for i := range snap.Processes {
		snap.Processes[i].WorkingDirectory = basenamePointer(snap.Processes[i].WorkingDirectory)
		snap.Processes[i].ProjectPath = basenamePointer(snap.Processes[i].ProjectPath)
	}
}

func SanitizeHistoryForExport(hist *model.History, includeProjectPath bool) {
	if hist == nil || includeProjectPath {
		return
	}
	for i := range hist.Processes {
		hist.Processes[i].WorkingDirectory = basenamePointer(hist.Processes[i].WorkingDirectory)
		hist.Processes[i].ProjectPath = basenamePointer(hist.Processes[i].ProjectPath)
	}
}

func SanitizeBuildsForExport(payload *client.BuildsPayload, includeProjectPath bool) {
	if payload == nil || includeProjectPath {
		return
	}
	for i := range payload.Builds {
		payload.Builds[i].ProjectPath = basename(payload.Builds[i].ProjectPath)
	}
}

func SanitizeLogsForExport(items *[]logs.DaemonLog, includeProjectPath bool) {
	if items == nil || includeProjectPath {
		return
	}
	for i := range *items {
		(*items)[i].Path = basename((*items)[i].Path)
	}
}

func basenamePointer(value *string) *string {
	if value == nil {
		return nil
	}
	result := basename(*value)
	return &result
}

// WriteJSON encodes v as indented JSON to w.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// WriteJSONLine writes one compact JSON value followed by a newline.
func WriteJSONLine(w io.Writer, v any) error {
	return json.NewEncoder(w).Encode(v)
}

// WriteProcessesCSV writes a stable, row-oriented process export.
func WriteProcessesCSV(w io.Writer, snap model.Snapshot) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{
		"sampled_at_ms", "pid", "parent_pid", "type", "name", "command_line", "working_directory", "project",
		"rss_mb", "resident_bytes", "virtual_bytes", "private_committed_bytes", "proportional_bytes", "physical_footprint_bytes", "swap_bytes", "peak_resident_bytes", "proportional_sampled_at_ms",
		"virtual_memory_mb", "swap_memory_mb", "thread_count", "read_bytes", "write_bytes",
		"read_operations", "write_operations", "minor_page_faults", "major_page_faults", "voluntary_context_switches",
		"involuntary_context_switches", "open_file_descriptors", "cpu_percent", "cpu_user_seconds_total", "cpu_system_seconds_total", "cpu_total_seconds_total", "cpu_cores_used", "logical_processor_count", "max_heap_mb", "min_heap_mb", "gc",
		"heap_used_mb", "heap_committed_mb", "heap_max_mb", "heap_sampled_at_ms", "heap_available", "metaspace_used_mb",
		"metaspace_committed_mb", "young_gc_count", "young_gc_time_ms", "young_gc_time_seconds", "full_gc_time_seconds", "concurrent_gc_time_seconds", "total_gc_time_seconds", "old_gc_count", "old_gc_time_ms", "java_version",
		"java_runtime_version", "java_vendor", "java_vm_name", "java_vm_version", "os_name", "os_arch",
		"active_processor_count", "start_time_ms", "status", "automated", "jvm_sampled_at_ms", "disk_read_bytes", "disk_write_bytes",
		"build_system", "runtime", "toolchain",
	}); err != nil {
		return err
	}
	for _, p := range snap.Processes {
		timesJSON, err := json.Marshal(p.JVMMeasurementTimes)
		if err != nil {
			return err
		}
		row := []string{
			fmt.Sprint(snap.SampledAtMs), fmt.Sprint(p.PID), fmt.Sprint(p.ParentPID), p.Type, p.Name, p.CommandLine,
			optionalString(p.WorkingDirectory), ProjectName(p), fmt.Sprint(p.RSSMemoryMB), optionalInt64(p.ResidentBytes), optionalInt64(p.VirtualBytes),
			optionalInt64(p.PrivateCommittedBytes), optionalInt64(p.ProportionalBytes), optionalInt64(p.PhysicalFootprintBytes), optionalInt64(p.SwapBytes), optionalInt64(p.PeakResidentBytes), optionalInt64(p.ProportionalSampledAtMs),
			optionalInt64(p.VirtualMemoryMB), optionalInt64(p.SwapMemoryMB), optionalInt64(p.ThreadCount), optionalInt64(p.ReadBytes), optionalInt64(p.WriteBytes),
			optionalInt64(p.ReadOperations), optionalInt64(p.WriteOperations), optionalInt64(p.MinorPageFaults), optionalInt64(p.MajorPageFaults),
			optionalInt64(p.VoluntaryContextSwitches), optionalInt64(p.InvoluntaryContextSwitches), optionalInt64(p.OpenFileDescriptors),
			CPUText(p.CPUPercent), optionalFloat64(p.CPUUserSecondsTotal), optionalFloat64(p.CPUSystemSecondsTotal), optionalFloat64(p.CPUTotalSecondsTotal), optionalFloat64(p.CPUCoresUsed), optionalInt64(p.LogicalProcessorCount), optionalInt64(p.MaxHeapMB), optionalInt64(p.MinHeapMB), GCText(p.GC), optionalInt64(p.HeapUsedMB),
			optionalInt64(p.HeapCommittedMB), optionalInt64(p.HeapMaxMB), optionalInt64(p.HeapSampledAtMs), fmt.Sprint(p.HeapAvailable),
			optionalInt64(p.MetaspaceUsedMB), optionalInt64(p.MetaspaceCommittedMB), optionalInt64(p.YoungGCCount), optionalInt64(p.YoungGCTimeMs),
			optionalFloat64(p.YoungGCTimeSeconds), optionalFloat64(p.FullGCTimeSeconds), optionalFloat64(p.ConcurrentGCTimeSeconds), optionalFloat64(p.TotalGCTimeSeconds), optionalInt64(p.OldGCCount), optionalInt64(p.OldGCTimeMs), optionalString(p.JavaVersion), optionalString(p.JavaRuntimeVersion),
			optionalString(p.JavaVendor), optionalString(p.JavaVMName), optionalString(p.JavaVMVersion), optionalString(p.OSName), optionalString(p.OSArch),
			optionalInt64(p.ActiveProcessorCount), fmt.Sprint(p.StartTimeMs), p.Status, fmt.Sprint(p.Automated), string(timesJSON),
			optionalInt64(p.DiskReadBytes), optionalInt64(p.DiskWriteBytes),
			string(p.EffectiveBuildSystem()), string(p.EffectiveRuntime()), string(p.EffectiveToolchain()),
		}
		if err := c.Write(row); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// WriteHistoryCSV writes timestamped process samples.
func WriteHistoryCSV(w io.Writer, hist model.History) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"sampled_at_ms", "pid", "type", "rss_mb", "heap_used_mb", "heap_committed_mb", "project", "heap_sampled_at_ms", "jvm_sampled_at_ms", "build_system", "runtime", "toolchain"}); err != nil {
		return err
	}
	for _, p := range hist.Processes {
		timesJSON, err := json.Marshal(p.JVMMeasurementTimes)
		if err != nil {
			return err
		}
		if err := c.Write([]string{fmt.Sprint(p.SampledAtMs), fmt.Sprint(p.PID), p.Type, fmt.Sprint(p.RSSMemoryMB), optionalInt64(p.HeapUsedMB), optionalInt64(p.HeapCommittedMB), ProjectName(p), optionalInt64(p.HeapSampledAtMs), string(timesJSON), string(p.EffectiveBuildSystem()), string(p.EffectiveRuntime()), string(p.EffectiveToolchain())}); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// WriteBuildsCSV writes build records.
func WriteBuildsCSV(w io.Writer, payload client.BuildsPayload) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"build_id", "daemon_pid", "status", "source", "agent", "agent_provider", "project_path", "duration_seconds"}); err != nil {
		return err
	}
	for _, b := range payload.Builds {
		duration := ""
		if b.DurationSeconds != nil {
			duration = fmt.Sprintf("%.3f", *b.DurationSeconds)
		}
		if err := c.Write([]string{b.BuildID, fmt.Sprint(b.DaemonPID), b.FinalStatus, b.InferredSource, b.Agent, b.AgentProvider, b.ProjectPath, duration}); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// WriteLogsCSV writes discovered daemon logs.
func WriteLogsCSV(w io.Writer, list []logs.DaemonLog) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"pid", "gradle_version", "path"}); err != nil {
		return err
	}
	for _, log := range list {
		if err := c.Write([]string{fmt.Sprint(log.PID), log.GradleVersion, log.Path}); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

func optionalInt64(v *int64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(*v)
}

func optionalFloat64(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.3f", *v)
}

// GCTimeText formats cumulative jstat GC time in seconds. Three decimals match
// jstat's precision while keeping the unit visible; unavailable values stay —.
func GCTimeText(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%.3f s", *v)
}

func optionalString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// WriteProcessesPlain prints one stable process snapshot without ANSI, separated by build system.
func WriteProcessesPlain(w io.Writer, snap model.Snapshot) {
	fmt.Fprintf(w, "sampled_at_ms=%d processes=%d\n", snap.SampledAtMs, len(snap.Processes))
	if len(snap.Processes) == 0 {
		fmt.Fprintln(w, "No Gradle-related processes are currently running.")
		return
	}
	now := snap.SampledAtMs
	if now == 0 {
		now = time.Now().UnixMilli()
	}

	byBS := make(map[model.BuildSystem][]model.Process)
	for _, p := range snap.Processes {
		bs := p.EffectiveBuildSystem()
		byBS[bs] = append(byBS[bs], p)
	}

	sectionIndex := 0
	for _, bs := range model.BuildSystemOrder {
		procs := byBS[bs]
		if len(procs) == 0 {
			continue
		}
		if sectionIndex > 0 {
			fmt.Fprintln(w)
		}
		sectionIndex++
		summary := model.AggregateResources(procs)
		fmt.Fprintf(w, "%s (%d)  %s RSS\n", strings.ToUpper(model.BuildSystemDisplayName(bs)), summary.ProcessCount, RSSText(summary.TotalRSSMB))
		writePlainSectionTable(w, bs, procs, now)
	}
}

func writePlainSectionTable(w io.Writer, bs model.BuildSystem, procs []model.Process, now int64) {
	comp := model.ClassifyRuntimeComposition(procs)
	isGradleJVM := bs == model.BuildSystemGradle && HasAnyJVMProcess(procs) && comp != model.RuntimeCompositionNativeOnly
	switch {
	case comp == model.RuntimeCompositionNativeOnly:
		fmt.Fprintf(w, "%-21s %7s %8s %8s %7s %8s %8s %8s  %-24s %s\n",
			"TYPE", "PID", "RSS", "FOOTPR", "CPU", "DISK_R", "DISK_W", "UPTIME", "PROJECT", "SIGNALS")
		for _, p := range procs {
			signals := strings.Join(ProcessSignals(p), " ")
			if signals == "" {
				signals = "-"
			}
			fmt.Fprintf(w, "%-21s %7d %8s %8s %7s %8s %8s %8s  %-24s %s\n",
				ProcessDisplay(p),
				p.PID,
				RSSText(p.RSSMemoryMB),
				BytesCompactText(p.PhysicalFootprintBytes),
				CPUText(p.CPUPercent),
				BytesCompactText(p.DiskReadBytes),
				BytesCompactText(p.DiskWriteBytes),
				Uptime(p.StartTimeMs, now),
				ProjectName(p), signals,
			)
		}
	case comp == model.RuntimeCompositionJVMOnly || isGradleJVM:
		fmt.Fprintf(w, "%-21s %-8s %7s %8s %7s %8s %8s  %-24s %s\n",
			"TYPE", "GC", "PID", "RSS", "CPU", "XMX", "UPTIME", "PROJECT", "SIGNALS")
		for _, p := range procs {
			signals := strings.Join(ProcessSignals(p), " ")
			if signals == "" {
				signals = "-"
			}
			fmt.Fprintf(w, "%-21s %-8s %7d %8s %7s %8s %8s  %-24s %s\n",
				ProcessDisplay(p),
				GCText(p.GC),
				p.PID,
				RSSText(p.RSSMemoryMB),
				CPUText(p.CPUPercent),
				HeapText(p.MaxHeapMB),
				Uptime(p.StartTimeMs, now),
				ProjectName(p), signals,
			)
		}
	default:
		fmt.Fprintf(w, "%-21s %-7s %7s %8s %7s %6s %8s  %-24s %s\n",
			"TYPE", "RUNTIME", "PID", "RSS", "CPU", "THR", "UPTIME", "PROJECT", "SIGNALS")
		for _, p := range procs {
			signals := strings.Join(ProcessSignals(p), " ")
			if signals == "" {
				signals = "-"
			}
			fmt.Fprintf(w, "%-21s %-7s %7d %8s %7s %6s %8s  %-24s %s\n",
				ProcessDisplay(p),
				model.RuntimeDisplayName(p.EffectiveRuntime()),
				p.PID,
				RSSText(p.RSSMemoryMB),
				CPUText(p.CPUPercent),
				OptionalInt64Text(p.ThreadCount, ""),
				Uptime(p.StartTimeMs, now),
				ProjectName(p), signals,
			)
		}
	}
}

// WriteProcessesDetailedPlain prints every process metric in a readable key/value view.
// Pointer-backed values use n/a when the platform or collector could not provide them.
func WriteProcessesDetailedPlain(w io.Writer, snap model.Snapshot) {
	fmt.Fprintf(w, "sampled_at_ms=%d processes=%d\n", snap.SampledAtMs, len(snap.Processes))
	if len(snap.Processes) == 0 {
		fmt.Fprintln(w, "No Gradle-related processes are currently running.")
		return
	}
	for i, p := range snap.Processes {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "process %d:\n", i+1)
		writeProcessMetric(w, "pid", fmt.Sprint(p.PID))
		writeProcessMetric(w, "parent_pid", fmt.Sprint(p.ParentPID))
		writeProcessMetric(w, "type", TypeDisplay(p.Type))
		writeProcessMetric(w, "name", TextOrNA(p.Name))
		writeProcessMetric(w, "command_line", TextOrNA(p.CommandLine))
		writeProcessMetric(w, "working_directory", OptionalStringText(p.WorkingDirectory))
		writeProcessMetric(w, "project", ProjectName(p))
		writeProcessMetric(w, "rss_mb", fmt.Sprint(p.RSSMemoryMB))
		writeProcessMetric(w, "resident_bytes", OptionalInt64Text(p.ResidentBytes, ""))
		writeProcessMetric(w, "virtual_bytes", OptionalInt64Text(p.VirtualBytes, ""))
		writeProcessMetric(w, "private_committed_bytes", OptionalInt64Text(p.PrivateCommittedBytes, ""))
		writeProcessMetric(w, "proportional_bytes", OptionalInt64Text(p.ProportionalBytes, ""))
		writeProcessMetric(w, "physical_footprint_bytes", OptionalInt64Text(p.PhysicalFootprintBytes, ""))
		writeProcessMetric(w, "swap_bytes", OptionalInt64Text(p.SwapBytes, ""))
		writeProcessMetric(w, "peak_resident_bytes", OptionalInt64Text(p.PeakResidentBytes, ""))
		writeProcessMetric(w, "virtual_memory_mb", OptionalInt64Text(p.VirtualMemoryMB, ""))
		writeProcessMetric(w, "swap_memory_mb", OptionalInt64Text(p.SwapMemoryMB, ""))
		writeProcessMetric(w, "threads", OptionalInt64Text(p.ThreadCount, ""))
		writeProcessMetric(w, "read_bytes", OptionalInt64Text(p.ReadBytes, ""))
		writeProcessMetric(w, "write_bytes", OptionalInt64Text(p.WriteBytes, ""))
		writeProcessMetric(w, "disk_read_bytes", OptionalInt64Text(p.DiskReadBytes, ""))
		writeProcessMetric(w, "disk_write_bytes", OptionalInt64Text(p.DiskWriteBytes, ""))
		writeProcessMetric(w, "read_operations", OptionalInt64Text(p.ReadOperations, ""))
		writeProcessMetric(w, "write_operations", OptionalInt64Text(p.WriteOperations, ""))
		writeProcessMetric(w, "minor_page_faults", OptionalInt64Text(p.MinorPageFaults, ""))
		writeProcessMetric(w, "major_page_faults", OptionalInt64Text(p.MajorPageFaults, ""))
		writeProcessMetric(w, "voluntary_context_switches", OptionalInt64Text(p.VoluntaryContextSwitches, ""))
		writeProcessMetric(w, "involuntary_context_switches", OptionalInt64Text(p.InvoluntaryContextSwitches, ""))
		writeProcessMetric(w, "open_file_descriptors", OptionalInt64Text(p.OpenFileDescriptors, ""))
		writeProcessMetric(w, "build_system", string(p.EffectiveBuildSystem()))
		writeProcessMetric(w, "runtime", string(p.EffectiveRuntime()))
		writeProcessMetric(w, "toolchain", string(p.EffectiveToolchain()))
		writeProcessMetric(w, "cpu_percent", CPUText(p.CPUPercent))
		if p.IsJVM() {
			writeProcessMetric(w, "max_heap_mb", OptionalInt64Text(p.MaxHeapMB, ""))
			writeProcessMetric(w, "min_heap_mb", OptionalInt64Text(p.MinHeapMB, ""))
			writeProcessMetric(w, "gc", GCText(p.GC))
			writeProcessMetric(w, "heap_used_mb", OptionalInt64Text(p.HeapUsedMB, ""))
			writeProcessMetric(w, "heap_committed_mb", OptionalInt64Text(p.HeapCommittedMB, ""))
			writeProcessMetric(w, "heap_max_mb", OptionalInt64Text(p.HeapMaxMB, ""))
			writeProcessMetric(w, "heap_percent", HeapPercentText(p.HeapUsedMB, p.HeapMaxMB))
			writeProcessMetric(w, "heap_sampled_at_ms", OptionalInt64Text(p.HeapSampledAtMs, ""))
			writeProcessMetric(w, "heap_available", fmt.Sprint(p.HeapAvailable))
			writeProcessMetric(w, "metaspace_used_mb", OptionalInt64Text(p.MetaspaceUsedMB, ""))
			writeProcessMetric(w, "metaspace_committed_mb", OptionalInt64Text(p.MetaspaceCommittedMB, ""))
			writeProcessMetric(w, "young_gc_count", OptionalInt64Text(p.YoungGCCount, ""))
			writeProcessMetric(w, "young_gc_time_ms", OptionalInt64Text(p.YoungGCTimeMs, ""))
			writeProcessMetric(w, "young_gc_time_seconds", GCTimeText(p.YoungGCTimeSeconds))
			writeProcessMetric(w, "full_gc_time_seconds", GCTimeText(p.FullGCTimeSeconds))
			writeProcessMetric(w, "concurrent_gc_time_seconds", GCTimeText(p.ConcurrentGCTimeSeconds))
			writeProcessMetric(w, "total_gc_time_seconds", GCTimeText(p.TotalGCTimeSeconds))
			writeProcessMetric(w, "old_gc_count", OptionalInt64Text(p.OldGCCount, ""))
			writeProcessMetric(w, "old_gc_time_ms", OptionalInt64Text(p.OldGCTimeMs, ""))
			writeProcessMetric(w, "java_version", OptionalStringText(p.JavaVersion))
			writeProcessMetric(w, "java_runtime_version", OptionalStringText(p.JavaRuntimeVersion))
			writeProcessMetric(w, "java_vendor", OptionalStringText(p.JavaVendor))
			writeProcessMetric(w, "java_vm_name", OptionalStringText(p.JavaVMName))
			writeProcessMetric(w, "java_vm_version", OptionalStringText(p.JavaVMVersion))
			writeProcessMetric(w, "os_name", OptionalStringText(p.OSName))
			writeProcessMetric(w, "os_arch", OptionalStringText(p.OSArch))
			writeProcessMetric(w, "active_processor_count", OptionalInt64Text(p.ActiveProcessorCount, ""))
		}
		writeProcessMetric(w, "start_time_ms", fmt.Sprint(p.StartTimeMs))
		writeProcessMetric(w, "status", TextOrNA(p.Status))
		writeProcessMetric(w, "automated", fmt.Sprint(p.Automated))
	}
}

func writeProcessMetric(w io.Writer, name, value string) {
	fmt.Fprintf(w, "  %s=%s\n", name, value)
}

func OptionalInt64Text(v *int64, unit string) string {
	if v == nil {
		return "n/a"
	}
	if unit == "" {
		return fmt.Sprint(*v)
	}
	return fmt.Sprintf("%d %s", *v, unit)
}

func OptionalStringText(v *string) string {
	if v == nil || strings.TrimSpace(*v) == "" {
		return "n/a"
	}
	return *v
}

func TextOrNA(v string) string {
	if strings.TrimSpace(v) == "" {
		return "n/a"
	}
	return v
}

// WriteHistoryPlain prints history rows.
func WriteHistoryPlain(w io.Writer, hist model.History) {
	fmt.Fprintf(w, "since_ms=%d count=%d\n", hist.SinceMs, hist.Count)
	for _, p := range hist.Processes {
		fmt.Fprintf(w, "  ts=%d pid=%-7d type=%-20s rss=%dMB\n",
			p.SampledAtMs, p.PID, p.Type, p.RSSMemoryMB)
	}
}

// WriteLogsPlain lists daemon logs.
func WriteLogsPlain(w io.Writer, list []logs.DaemonLog) {
	fmt.Fprintf(w, "daemon_logs=%d\n", len(list))
	for _, log := range list {
		if strings.EqualFold(log.Tool, "bazel") || (log.GradleVersion == "" && log.Tool != "") {
			tool := strings.ToLower(log.Tool)
			source := log.Source
			if source == "" {
				source = "-"
			}
			fmt.Fprintf(w, "  pid=%-7d %s=%-14s %s\n", log.PID, tool, source, log.Path)
			continue
		}
		fmt.Fprintf(w, "  pid=%-7d gradle=%-8s %s\n", log.PID, log.GradleVersion, log.Path)
	}
}

// WriteLogTailPlain prints a log tail.
func WriteLogTailPlain(w io.Writer, tail logs.Tail) {
	if strings.EqualFold(tail.Tool, "bazel") || (tail.GradleVersion == "" && tail.Tool != "") {
		tool := strings.ToLower(tail.Tool)
		source := tail.Source
		if source == "" {
			source = "-"
		}
		fmt.Fprintf(w, "pid=%d %s=%s lines=%d events=%d\n",
			tail.PID, tool, source, len(tail.Lines), len(tail.Events))
	} else {
		fmt.Fprintf(w, "pid=%d gradle=%s lines=%d events=%d\n",
			tail.PID, tail.GradleVersion, len(tail.Lines), len(tail.Events))
	}
	for _, line := range tail.Lines {
		fmt.Fprintln(w, line)
	}
}

// WriteBuildsPlain prints builds.
func WriteBuildsPlain(w io.Writer, payload client.BuildsPayload) {
	fmt.Fprintf(w, "builds=%d matching=%d failures=%d average_duration=%s latest_status=%s\n", payload.Count, payload.Summary.Count, payload.Summary.FailureCount, optionalFloat(payload.Summary.AverageDurationSeconds), valueOrDash(payload.Summary.LatestStatus))
	for _, b := range payload.Builds {
		dur := "-"
		if b.DurationSeconds != nil {
			dur = fmt.Sprintf("%.1fs", *b.DurationSeconds)
		}
		agent := b.Agent
		if agent == "" {
			agent = "-"
		}
		provider := b.AgentProvider
		if provider == "" {
			provider = "-"
		}
		fmt.Fprintf(w, "  id=%-36s pid=%-7d status=%-20s source=%-8s agent=%-20s provider=%-10s dur=%s  %s\n",
			truncate(b.BuildID, 36), b.DaemonPID, b.FinalStatus, b.InferredSource, truncate(agent, 20), truncate(provider, 10), dur, truncate(b.ProjectPath, 40))
	}
}

func optionalFloat(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.3fs", *v)
}

func valueOrDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

// WriteHealthPlain prints health.
func WriteHealthPlain(w io.Writer, h model.Health) {
	fmt.Fprintf(w, "status=%s version=%s socket=%s samples=%d",
		h.Status, h.Version, h.Socket, h.SampleCount)
	if h.DBPath != "" {
		fmt.Fprintf(w, " db=%s", h.DBPath)
	}
	fmt.Fprintln(w)
}

// WriteHostPlain prints a compact host summary for terminal use.
func WriteHostPlain(w io.Writer, host platform.HostMetrics) {
	scope := string(host.Scope)
	if strings.TrimSpace(scope) == "" {
		scope = "n/a"
	}
	fmt.Fprintf(w, "sampled_at_ms=%d scope=%s\n", host.SampledAtMs, scope)
	fmt.Fprintf(w, "logical_processors=%s\n", plainIntMetric(host.LogicalProcessors))
	fmt.Fprintf(w, "cpu_usage_percent=%s\n", plainRealMetric(host.CPUUsagePercent, "%"))
	fmt.Fprintf(w, "memory_used=%s\n", plainBytesMetric(host.MemoryUsedBytes))
	fmt.Fprintf(w, "memory_available=%s\n", plainBytesMetric(host.MemoryAvailableBytes))
	fmt.Fprintf(w, "memory_total=%s\n", plainBytesMetric(host.MemoryTotalBytes))
	fmt.Fprintf(w, "swap_used=%s\n", plainBytesMetric(host.SwapUsedBytes))
	fmt.Fprintf(w, "swap_total=%s\n", plainBytesMetric(host.SwapTotalBytes))
	fmt.Fprintf(w, "memory_pressure=%s\n", plainStringMetric(host.MemoryPressureLevel))
	fmt.Fprintf(w, "thermal_state=%s\n", plainStringMetric(host.ThermalState))
	fmt.Fprintf(w, "commit_used=%s\n", plainBytesMetric(host.CommitUsedBytes))
	fmt.Fprintf(w, "commit_limit=%s\n", plainBytesMetric(host.CommitLimitBytes))
	fmt.Fprintf(w, "load1=%s load5=%s load15=%s\n",
		plainRealMetric(host.Load1, ""),
		plainRealMetric(host.Load5, ""),
		plainRealMetric(host.Load15, ""),
	)
}

func plainIntMetric(m platform.IntMetric) string {
	if m.Value == nil || m.Availability != platform.Available {
		return "n/a"
	}
	return fmt.Sprintf("%d", *m.Value)
}

func plainRealMetric(m platform.RealMetric, unit string) string {
	if m.Value == nil || m.Availability != platform.Available {
		return "n/a"
	}
	if unit == "" {
		return fmt.Sprintf("%.2f", *m.Value)
	}
	return fmt.Sprintf("%.2f%s", *m.Value, unit)
}

func plainBytesMetric(m platform.IntMetric) string {
	if m.Value == nil || m.Availability != platform.Available {
		return "n/a"
	}
	return RSSText(*m.Value / (1024 * 1024))
}

func plainStringMetric(m platform.StringMetric) string {
	if m.Value == nil || m.Availability != platform.Available || strings.TrimSpace(*m.Value) == "" {
		return "n/a"
	}
	return *m.Value
}

// TypeDisplay maps API type codes to short labels.
func TypeDisplay(t string) string {
	switch t {
	case "GRADLE_DAEMON":
		return "Gradle daemon"
	case "BAZEL_SERVER":
		return "Bazel server"
	case "BAZEL_TEST":
		return "Bazel test"
	case "BAZEL_WORKER":
		return "Bazel worker"
	case "GRADLE_WRAPPER":
		return "Gradle wrapper"
	case "KOTLIN_DAEMON":
		return "Kotlin daemon"
	case "KOTLIN_TOOLCHAIN":
		return "Kotlin Toolchain"
	case "TEST_WORKER":
		return "Gradle test worker"
	case "GRADLE_WORKER":
		return "Gradle worker"
	case "UNKNOWN_GRADLE_WORKER":
		return "Unknown Gradle worker"
	case "JAVA_GRADLE_RELATED":
		return "Java (Gradle)"
	case "XCODE_BUILD":
		return "Xcode build"
	case "XCODE_BUILD_SERVICE":
		return "Xcode build service"
	case "XCODE_COMPILER":
		return "Xcode compiler"
	case "XCODE_TOOL":
		return "Xcode tool"
	default:
		if t == "" {
			return "n/a"
		}
		return t
	}
}

// ProcessDisplay returns a toolchain-aware user-facing process name (e.g., "Bazel Kotlin worker",
// "Bazel Java worker", "Bazel Swift worker", "Swift compiler", "Clang compiler"), falling back
// to TypeDisplay(p.Type).
func ProcessDisplay(p model.Process) string {
	tc := p.EffectiveToolchain()
	switch p.Type {
	case "BAZEL_WORKER":
		switch tc {
		case model.ToolchainKotlin:
			return "Bazel Kotlin worker"
		case model.ToolchainJava:
			return "Bazel Java worker"
		case model.ToolchainSwift:
			return "Bazel Swift worker"
		case model.ToolchainClang:
			return "Bazel Clang worker"
		case model.ToolchainCPP:
			return "Bazel C++ worker"
		case model.ToolchainGo:
			return "Bazel Go worker"
		case model.ToolchainRust:
			return "Bazel Rust worker"
		}
	case "BAZEL_TEST":
		switch tc {
		case model.ToolchainKotlin:
			return "Bazel Kotlin test"
		case model.ToolchainJava:
			return "Bazel Java test"
		case model.ToolchainSwift:
			return "Bazel Swift test"
		case model.ToolchainCPP:
			return "Bazel C++ test"
		case model.ToolchainGo:
			return "Bazel Go test"
		case model.ToolchainRust:
			return "Bazel Rust test"
		case model.ToolchainClang:
			return "Bazel Clang test"
		}
	case "XCODE_COMPILER":
		switch tc {
		case model.ToolchainSwift:
			return "Swift compiler"
		case model.ToolchainClang:
			return "Clang compiler"
		}
	}
	return TypeDisplay(p.Type)
}

// IsJVMProcess reports whether p executes on a JVM using its explicit runtime classification
// (with conservative fallback for older snapshots).
func IsJVMProcess(p model.Process) bool {
	return p.IsJVM()
}

// IsJVMProcessType reports whether t represents a JVM process (as opposed to a native Xcode binary).
// Prefer IsJVMProcess(p) whenever a full model.Process is available.
func IsJVMProcessType(t string) bool {
	switch t {
	case "XCODE_BUILD", "XCODE_BUILD_SERVICE", "XCODE_COMPILER", "XCODE_TOOL":
		return false
	default:
		return true
	}
}

// HasAnyJVMProcess reports whether at least one process in the slice is JVM-backed.
func HasAnyJVMProcess(processes []model.Process) bool {
	for _, p := range processes {
		if p.IsJVM() {
			return true
		}
	}
	return false
}

// BytesCompactText formats a byte count compactly (B, KB, MB, GB) or n/a when nil.
func BytesCompactText(v *int64) string {
	if v == nil {
		return "n/a"
	}
	b := *v
	if b < 0 {
		return "n/a"
	}
	switch {
	case b >= 1024*1024*1024:
		gb := float64(b) / (1024 * 1024 * 1024)
		if gb == float64(int64(gb)) {
			return fmt.Sprintf("%d GB", int64(gb))
		}
		return fmt.Sprintf("%.1f GB", gb)
	case b >= 1024*1024:
		return fmt.Sprintf("%d MB", b/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%d KB", b/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// CPUText formats CPU percent or n/a.
func CPUText(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", *v)
}

// HeapText formats a live heap measurement or n/a when the probe was unavailable.
func HeapText(v *int64) string {
	if v == nil {
		return "n/a"
	}
	return formatBytesMB(*v)
}

// HeapPercentText formats live heap as a percentage of the observed JVM max.
func HeapPercentText(used, max *int64) string {
	if used == nil || max == nil || *max <= 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", float64(*used)*100/float64(*max))
}

// GCText formats a garbage collector name or n/a when it was unavailable.
func GCText(v *string) string {
	if v == nil || *v == "" {
		return "n/a"
	}
	return *v
}

const (
	// MemoryWarnMB and MemoryCritMB match the desktop live-monitor thresholds.
	MemoryWarnMB = int64(4_096)
	MemoryCritMB = int64(8_192)
)

// ProcessSignals returns compact operator-facing signals for a live process.
func ProcessSignals(p model.Process) []string {
	signals := make([]string, 0, 2)
	if p.RSSMemoryMB >= MemoryCritMB {
		signals = append(signals, "CRIT MEM")
	} else if p.RSSMemoryMB >= MemoryWarnMB {
		signals = append(signals, "HIGH MEM")
	}
	if p.Automated {
		signals = append(signals, "AUTOMATED")
	}
	return signals
}

// formatBytesMB formats a megabyte count compactly.
func formatBytesMB(mb int64) string {
	if mb >= 1024 {
		gb := float64(mb) / 1024.0
		if gb == float64(int64(gb)) {
			return fmt.Sprintf("%d GB", int64(gb))
		}
		return fmt.Sprintf("%.1f GB", gb)
	}
	return fmt.Sprintf("%d MB", mb)
}

// RSSText formats RSS.
func RSSText(mb int64) string {
	return formatBytesMB(mb)
}

// ProjectName picks project or cwd basename.
func ProjectName(p model.Process) string {
	if p.ProjectPath != nil && strings.TrimSpace(*p.ProjectPath) != "" {
		return basename(*p.ProjectPath)
	}
	if p.WorkingDirectory != nil && strings.TrimSpace(*p.WorkingDirectory) != "" {
		return basename(*p.WorkingDirectory)
	}
	return "—"
}

// Uptime formats elapsed time since start.
func Uptime(startMs, nowMs int64) string {
	if startMs <= 0 {
		return "n/a"
	}
	seconds := (nowMs - startMs) / 1000
	if seconds < 0 {
		seconds = 0
	}
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm", seconds/60)
	case seconds < 86400:
		return fmt.Sprintf("%dh %dm", seconds/3600, (seconds/60)%60)
	default:
		return fmt.Sprintf("%dd %dh", seconds/86400, (seconds/3600)%24)
	}
}

func basename(path string) string {
	path = strings.TrimRight(path, "/\\")
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 {
		return path[i+1:]
	}
	return path
}

// WriteSessionsPlain prints a compact table of persisted build observation sessions.
func WriteSessionsPlain(w io.Writer, list []sessions.BuildSessionSummary) {
	fmt.Fprintf(w, "sessions=%d\n", len(list))
	if len(list) == 0 {
		return
	}
	fmt.Fprintf(w, "%-20s %-8s %-8s %-12s %8s %9s %8s %5s  %s\n",
		"SESSION", "SYSTEM", "MODE", "OUTCOME", "PEAK RSS", "FOOTPRINT", "CPU(s)", "PAR", "PROJECT")
	for _, s := range list {
		cpuText := "n/a"
		if s.TotalCPUSeconds != nil {
			cpuText = fmt.Sprintf("%.1fs", *s.TotalCPUSeconds)
		}
		project := basename(s.RootProjectPath)
		if project == "" {
			project = "—"
		}
		fmt.Fprintf(w, "%-20s %-8s %-8s %-12s %8s %9s %8s %5d  %s\n",
			truncate(s.SessionID, 20),
			valueOrDash(s.Ecosystem),
			valueOrDash(s.Mode),
			valueOrDash(s.Outcome),
			RSSText(s.TotalPeakRSSMB),
			BytesCompactText(s.TotalPeakFootprintBytes),
			cpuText,
			s.MaxParallelism,
			truncate(project, 32),
		)
	}
}

// WriteSessionSummaryPlain prints a full build observation session summary with role rollups.
func WriteSessionSummaryPlain(w io.Writer, s sessions.BuildSessionSummary) {
	durText := "running"
	if s.EndedAtMs > 0 && s.EndedAtMs >= s.StartedAtMs {
		durText = fmt.Sprintf("%.2fs", float64(s.EndedAtMs-s.StartedAtMs)/1000.0)
	}
	cpuText := "n/a"
	if s.TotalCPUSeconds != nil {
		cpuText = fmt.Sprintf("%.2fs", *s.TotalCPUSeconds)
	}
	fmt.Fprintf(w, "session=%s ecosystem=%s mode=%s outcome=%s duration=%s\n",
		s.SessionID, valueOrDash(s.Ecosystem), valueOrDash(s.Mode), valueOrDash(s.Outcome), durText)
	if s.RootProjectPath != "" {
		fmt.Fprintf(w, "project=%s\n", s.RootProjectPath)
	}
	fmt.Fprintf(w, "peak_rss=%s peak_footprint=%s total_cpu=%s max_parallelism=%d observed_processes=%d disk_read=%s disk_write=%s\n",
		RSSText(s.TotalPeakRSSMB),
		BytesCompactText(s.TotalPeakFootprintBytes),
		cpuText,
		s.MaxParallelism,
		s.ObservedProcessCount,
		BytesCompactText(s.TotalDiskReadBytes),
		BytesCompactText(s.TotalDiskWriteBytes),
	)
	if s.ConcurrentOverlap {
		fmt.Fprintln(w, "warning: concurrent same-ecosystem build overlapped this session; non-anchored processes are marked ambiguous")
	}
	if len(s.Roles) > 0 {
		fmt.Fprintf(w, "\n%-21s %5s %5s %8s %9s %8s %8s %8s\n",
			"ROLE", "PROCS", "PAR", "PEAK RSS", "FOOTPRINT", "CPU(s)", "DISK R", "DISK W")
		for _, r := range s.Roles {
			rCPU := "n/a"
			if r.TotalCPUSeconds != nil {
				rCPU = fmt.Sprintf("%.1fs", *r.TotalCPUSeconds)
			}
			fmt.Fprintf(w, "%-21s %5d %5d %8s %9s %8s %8s %8s\n",
				TypeDisplay(r.Role), r.ObservedProcesses, r.MaxParallelism,
				RSSText(r.PeakRSSMB), BytesCompactText(r.PeakFootprintBytes),
				rCPU, BytesCompactText(r.DiskReadBytes), BytesCompactText(r.DiskWriteBytes),
			)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return s[:n-1] + "…"
}
