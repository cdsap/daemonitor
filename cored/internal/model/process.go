package model

import "github.com/cdsap/daemonitor/cored/internal/telemetry"

// Process is an IPC snapshot of a Gradle-related process.
// Field names mirror the Kotlin GradleProcess domain for dual-run clients.
type Process struct {
	// JVMFlags is retained once per incarnation and served through the metadata endpoint.
	JVMFlags  *JVMFlagsMetadata `json:"-"`
	PID       int32             `json:"pid"`
	ParentPID int32             `json:"parent_pid"`
	// Owner identity bridges unclassified OS wrappers. Subtree totals include the
	// server itself and all sampled descendants; own-process metrics stay intact.
	OwnerPID                   int32          `json:"owner_pid,omitempty"`
	OwnerStartTimeMs           int64          `json:"owner_start_time_ms,omitempty"`
	SubtreeRSSMemoryMB         *int64         `json:"subtree_rss_memory_mb,omitempty"`
	SubtreeCPUPercent          *float64       `json:"subtree_cpu_percent,omitempty"`
	ActiveWorkerCount          int            `json:"active_worker_count"`
	ActiveSandboxedActionCount int            `json:"active_sandboxed_action_count"`
	Type                       string         `json:"type"`
	BuildSystem                BuildSystem    `json:"build_system,omitempty"`
	Runtime                    ProcessRuntime `json:"runtime,omitempty"`
	Toolchain                  Toolchain      `json:"toolchain,omitempty"`
	Name                       string         `json:"name"`
	CommandLine                string         `json:"command_line"`
	WorkingDirectory           *string        `json:"working_directory"`
	ProjectPath                *string        `json:"project_path"`
	BazelOutputBase            string         `json:"bazel_output_base,omitempty"`
	BazelInstallBase           string         `json:"bazel_install_base,omitempty"`
	RSSMemoryMB                int64          `json:"rss_memory_mb"`
	VirtualMemoryMB            *int64         `json:"virtual_memory_mb"`
	SwapMemoryMB               *int64         `json:"swap_memory_mb"`
	// Platform-faithful memory metrics. A nil value means the platform does not
	// expose that measurement; it is never filled with a different metric.
	ResidentBytes              *int64   `json:"resident_bytes"`
	VirtualBytes               *int64   `json:"virtual_bytes"`
	PrivateCommittedBytes      *int64   `json:"private_committed_bytes"`
	ProportionalBytes          *int64   `json:"proportional_bytes"`
	PhysicalFootprintBytes     *int64   `json:"physical_footprint_bytes"`
	SwapBytes                  *int64   `json:"swap_bytes"`
	PeakResidentBytes          *int64   `json:"peak_resident_bytes"`
	ProportionalSampledAtMs    *int64   `json:"proportional_sampled_at_ms"`
	ThreadCount                *int64   `json:"thread_count"`
	ReadBytes                  *int64   `json:"read_bytes"`
	WriteBytes                 *int64   `json:"write_bytes"`
	DiskReadBytes              *int64   `json:"disk_read_bytes"`
	DiskWriteBytes             *int64   `json:"disk_write_bytes"`
	ReadOperations             *int64   `json:"read_operations"`
	WriteOperations            *int64   `json:"write_operations"`
	MinorPageFaults            *int64   `json:"minor_page_faults"`
	MajorPageFaults            *int64   `json:"major_page_faults"`
	VoluntaryContextSwitches   *int64   `json:"voluntary_context_switches"`
	InvoluntaryContextSwitches *int64   `json:"involuntary_context_switches"`
	OpenFileDescriptors        *int64   `json:"open_file_descriptors"`
	CPUPercent                 *float64 `json:"cpu_percent"`
	CPUUserSecondsTotal        *float64 `json:"cpu_user_seconds_total"`
	CPUSystemSecondsTotal      *float64 `json:"cpu_system_seconds_total"`
	CPUTotalSecondsTotal       *float64 `json:"cpu_total_seconds_total"`
	CPUCoresUsed               *float64 `json:"cpu_cores_used"`
	LogicalProcessorCount      *int64   `json:"logical_processor_count"`
	MaxHeapMB                  *int64   `json:"max_heap_mb"`
	MinHeapMB                  *int64   `json:"min_heap_mb"`
	GC                         *string  `json:"gc"`
	// Live heap from jcmd/jstat (Gradle/Kotlin daemons and eligible workers). Null used/committed when
	// unavailable — never coerced to zero. Distinct from MaxHeapMB (-Xmx).
	HeapUsedMB             *int64 `json:"heap_used_mb"`
	HeapCommittedMB        *int64 `json:"heap_committed_mb"`
	HeapMaxMB              *int64 `json:"heap_max_mb"`
	HeapSampledAtMs        *int64 `json:"heap_sampled_at_ms"`
	JVMAdvancedSampledAtMs *int64 `json:"jvm_advanced_sampled_at_ms"`
	// Successful acquisition completion by JVM family, in Unix milliseconds.
	// Nil is unknown (legacy) or unavailable; never infer these from SampledAtMs.
	JVMMeasurementTimes  map[string]int64 `json:"jvm_sampled_at_ms"`
	HeapAvailable        bool             `json:"heap_available"`
	MetaspaceUsedMB      *int64           `json:"metaspace_used_mb"`
	MetaspaceCommittedMB *int64           `json:"metaspace_committed_mb"`
	YoungGCCount         *int64           `json:"young_gc_count"`
	YoungGCTimeMs        *int64           `json:"young_gc_time_ms"`
	// Cumulative jstat -gc times, in seconds; null means unavailable.
	YoungGCTimeSeconds      *float64                  `json:"young_gc_time_seconds"`
	FullGCTimeSeconds       *float64                  `json:"full_gc_time_seconds"`
	ConcurrentGCTimeSeconds *float64                  `json:"concurrent_gc_time_seconds"`
	TotalGCTimeSeconds      *float64                  `json:"total_gc_time_seconds"`
	OldGCCount              *int64                    `json:"old_gc_count"`
	OldGCTimeMs             *int64                    `json:"old_gc_time_ms"`
	FullGCCount             *int64                    `json:"full_gc_count"`
	ConcurrentGCCount       *int64                    `json:"concurrent_gc_count"`
	TotalGCCount            *int64                    `json:"total_gc_count"`
	MemoryPools             []JVMMemoryPool           `json:"memory_pools,omitempty"`
	CodeCache               []JVMMemoryPool           `json:"code_cache,omitempty"`
	JIT                     *JITMetrics               `json:"jit,omitempty"`
	Classes                 *ClassMetrics             `json:"classes,omitempty"`
	Safepoints              *SafepointMetrics         `json:"safepoints,omitempty"`
	JavaVersion             *string                   `json:"java_version"`
	JavaRuntimeVersion      *string                   `json:"java_runtime_version"`
	JavaVendor              *string                   `json:"java_vendor"`
	JavaVMName              *string                   `json:"java_vm_name"`
	JavaVMVersion           *string                   `json:"java_vm_version"`
	OSName                  *string                   `json:"os_name"`
	OSArch                  *string                   `json:"os_arch"`
	ActiveProcessorCount    *int64                    `json:"active_processor_count"`
	HeapProbeDiagnostics    []ProbeDiagnostic         `json:"heap_probe_diagnostics,omitempty"`
	StartTimeMs             int64                     `json:"start_time_ms"`
	Status                  string                    `json:"status"`
	Automated               bool                      `json:"automated"`
	SampledAtMs             int64                     `json:"sampled_at_ms"`
	ResourceScope           telemetry.ResourceScope   `json:"resource_scope"`
	Resource                telemetry.ResourceMetrics `json:"resource"`
}

type JVMRawValue struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

type JVMMemoryPool struct {
	Name      string       `json:"name"`
	Source    string       `json:"source"`
	Used      JVMRawValue  `json:"used"`
	Committed JVMRawValue  `json:"committed,omitzero"`
	Max       JVMRawValue  `json:"max"`
	Peak      *JVMRawValue `json:"peak,omitempty"`
}

type JITMetrics struct {
	CompiledCount          *int64   `json:"compiled_count"`
	FailedCount            *int64   `json:"failed_count"`
	InvalidCount           *int64   `json:"invalid_count"`
	CompilationTimeSeconds *float64 `json:"compilation_time_seconds"`
}

type ClassMetrics struct {
	LoadedClasses      *int64   `json:"loaded"`
	UnloadedClasses    *int64   `json:"unloaded_total"`
	LoadedClassesTotal *int64   `json:"loaded_total"`
	ClassTimeSeconds   *float64 `json:"time_seconds"`
}

type SafepointMetrics struct {
	SafepointCount      *int64 `json:"count"`
	SafepointTimeNs     *int64 `json:"time_ns"`
	SafepointSyncTimeNs *int64 `json:"sync_time_ns"`
	ApplicationTimeNs   *int64 `json:"application_time_ns"`
}

// ProbeDiagnostic is a safe, stable summary of a failed JVM tool attempt.
// It intentionally excludes command output and JVM system properties.
type ProbeDiagnostic struct {
	Tool      string `json:"tool"`
	Operation string `json:"operation"`
	Category  string `json:"category"`
}

// Snapshot is the `/v1/processes` response body.
type Snapshot struct {
	SampledAtMs int64                 `json:"sampled_at_ms"`
	Host        telemetry.HostMetrics `json:"host"`
	Processes   []Process             `json:"processes"`
}

// History is the `/v1/processes/history` response body.
type History struct {
	SinceMs   int64     `json:"since_ms"`
	Count     int       `json:"count"`
	Processes []Process `json:"processes"`
}

// Health is the `/v1/health` response body.
type Health struct {
	HostID             string `json:"host_id,omitempty"`
	CoreInstanceID     string `json:"core_instance_id,omitempty"`
	StorageID          string `json:"storage_id,omitempty"`
	PersistenceReady   bool   `json:"persistence_ready"`
	LastPersistedAtMs  int64  `json:"last_persisted_at_ms,omitempty"`
	PersistenceError   string `json:"persistence_error,omitempty"`
	ProcessSampleReady bool   `json:"process_sample_ready"`
	ProcessSampledAtMs int64  `json:"process_sampled_at_ms"`
	Status             string `json:"status"`
	Version            string `json:"version"`
	Distribution       string `json:"distribution"`
	Socket             string `json:"socket"`
	SampleCount        int64  `json:"sample_count"`
	DBPath             string `json:"db_path,omitempty"`
	RetentionMs        int64  `json:"retention_ms"`
	PID                int    `json:"pid"`
}

// Capabilities is the `/v1/capabilities` response body.
type Capabilities struct {
	SchemaVersion   int                        `json:"schema_version"`
	Platform        string                     `json:"platform"`
	SampledAtMs     int64                      `json:"sampled_at_ms"`
	Metrics         []CapabilityMetric         `json:"metrics"`
	Diagnostics     *DiagnosticsCapability     `json:"diagnostics,omitempty"`
	Lifecycle       *LifecycleCapability       `json:"lifecycle,omitempty"`
	HostCorrelation *HostCorrelationCapability `json:"host_correlation,omitempty"`
}

// DiagnosticsCapability is additive. Its absence means the core has no diagnostics endpoint.
type DiagnosticsCapability struct {
	SchemaVersions []int                `json:"schema_versions"`
	MaxWindowMs    int64                `json:"max_window_ms"`
	MaxSamples     int                  `json:"max_samples"`
	Rules          []DiagnosticRuleInfo `json:"rules"`
}

type DiagnosticRuleInfo struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// LifecycleCapability is additive. Its absence means this core has no timeline endpoint.
type LifecycleCapability struct {
	SchemaVersions []int `json:"schema_versions"`
	MaxWindowMs    int64 `json:"max_window_ms"`
	MaxLanes       int   `json:"max_lanes"`
	GapThresholdMs int64 `json:"gap_threshold_ms"`
}

// HostCorrelationCapability is additive. Retention live_only means historical host samples are not stored.
type HostCorrelationCapability struct {
	SchemaVersions []int  `json:"schema_versions"`
	MaxWindowMs    int64  `json:"max_window_ms"`
	ToleranceMs    int64  `json:"tolerance_ms"`
	Retention      string `json:"retention"`
}

// HostMetrics is a compact host view for TUI/clients that only need the common
// optional measurements. The core `/v1/host` payload remains telemetry.HostMetrics.
type HostMetrics struct {
	SampledAtMs          int64      `json:"sampled_at_ms"`
	LogicalProcessors    IntMetric  `json:"logical_processors"`
	CPUUsagePercent      RealMetric `json:"cpu_usage_percent"`
	MemoryTotalBytes     IntMetric  `json:"memory_total_bytes"`
	MemoryAvailableBytes IntMetric  `json:"memory_available_bytes"`
	MemoryUsedBytes      IntMetric  `json:"memory_used_bytes"`
}

type IntMetric struct {
	Availability string `json:"availability"`
	Value        *int64 `json:"value"`
	SampledAtMs  int64  `json:"sampled_at_ms,omitempty"`
}

type RealMetric struct {
	Availability string   `json:"availability"`
	Value        *float64 `json:"value"`
	SampledAtMs  int64    `json:"sampled_at_ms,omitempty"`
}

// CapabilityMetric is one optional metric's availability on this host.
type CapabilityMetric struct {
	MetricName   string `json:"metric_name"`
	Availability string `json:"availability"`
	Unit         string `json:"unit,omitempty"`
	Source       string `json:"source,omitempty"`
	Platform     string `json:"platform,omitempty"`
	Description  string `json:"description,omitempty"`
}

// SelfMetrics is the `/v1/self` response for collector overhead.
type SelfMetrics struct {
	JVMProbeBudgetMs int64             `json:"jvm_probe_budget_ms"`
	SchemaVersion    int               `json:"schema_version"`
	Platform         string            `json:"platform"`
	SampledAtMs      int64             `json:"sampled_at_ms"`
	Metrics          any               `json:"metrics"`
	Cadences         CollectorCadences `json:"cadences"`
	ProbeConcurrency int               `json:"probe_concurrency"`
}

// MetricRecord is one normalized metric sample for machine-readable exports.
type MetricRecord struct {
	SchemaVersion     int    `json:"schema_version"`
	MetricName        string `json:"metric_name"`
	Unit              string `json:"unit"`
	Value             any    `json:"value"`
	Source            string `json:"source"`
	CollectionTimeMs  int64  `json:"collection_timestamp_ms"`
	MeasurementTimeMs *int64 `json:"measurement_timestamp_ms"`
	ProcessIdentity   string `json:"process_identity,omitempty"`
	PID               int32  `json:"pid,omitempty"`
}

// CollectorCadences exposes provisional independent sampling intervals.
type CollectorCadences struct {
	ProcessOSMs       int64 `json:"process_os_ms"`
	HostMs            int64 `json:"host_ms"`
	JVMHeapGCMs       int64 `json:"jvm_heap_gc_ms"`
	JVMJITCodeCacheMs int64 `json:"jvm_jit_code_cache_ms"`
	LinuxPSSMs        int64 `json:"linux_pss_ms"`
	ContainerJobMs    int64 `json:"container_job_ms"`
}

// ProcessEvent is one lifecycle row from process_events (schema_version 1).
type ProcessEvent struct {
	SchemaVersion     int    `json:"schema_version"`
	EventType         string `json:"event_type"`
	TimestampMs       int64  `json:"timestamp_ms"`
	ProcessInstanceID string `json:"process_instance_id"`
	PID               int32  `json:"pid"`
	ProcessType       string `json:"process_type,omitempty"`
	Source            string `json:"source"`
}

// Events is the `/v1/events` response body.
type Events struct {
	SchemaVersion int            `json:"schema_version"`
	SinceMs       int64          `json:"since_ms"`
	Count         int            `json:"count"`
	Events        []ProcessEvent `json:"events"`
}

const (
	LifecycleSchemaVersion  = 1
	MaxLifecycleWindowMs    = int64(7 * 24 * 60 * 60 * 1000)
	MaxLifecycleLanes       = 500
	LifecycleGapThresholdMs = int64(120_000)
)

// LifecycleLane is one incarnation on one host. CreateTimeMs is the OS start.
// FirstObservedMs is when Daemonitor first saw it. ExitTimeMs is never filled:
// disappearance is a missed poll, not an exit timestamp.
type LifecycleLane struct {
	SchemaVersion             int            `json:"schema_version"`
	ProcessInstanceID         string         `json:"process_instance_id"`
	HostID                    string         `json:"host_id"`
	PID                       int32          `json:"pid"`
	CreateTimeMs              int64          `json:"create_time_ms"`
	FirstObservedMs           int64          `json:"first_observed_ms"`
	LastObservedMs            int64          `json:"last_observed_ms"`
	State                     string         `json:"state"`
	DisappearanceDetectedAtMs *int64         `json:"disappearance_detected_at_ms,omitempty"`
	ExitTimeMs                *int64         `json:"exit_time_ms"`
	ProcessType               string         `json:"process_type,omitempty"`
	Ecosystem                 string         `json:"ecosystem,omitempty"`
	Association               string         `json:"association"`
	Sessions                  []string       `json:"sessions"`
	Gaps                      []LifecycleGap `json:"gaps"`
	Limitations               []string       `json:"limitations"`
}

// LifecycleGap is an interval with no samples. The process is not treated as exited.
type LifecycleGap struct {
	FromMs  int64  `json:"from_ms"`
	UntilMs int64  `json:"until_ms"`
	State   string `json:"state"`
}

// Lifecycle is the `/v1/lifecycle` response body.
type Lifecycle struct {
	SchemaVersion int             `json:"schema_version"`
	HostID        string          `json:"host_id"`
	SinceMs       int64           `json:"since_ms"`
	UntilMs       int64           `json:"until_ms"`
	Count         int             `json:"count"`
	Limitations   []string        `json:"limitations"`
	Lanes         []LifecycleLane `json:"lanes"`
}
