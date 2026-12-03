package poll

import (
	"context"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/commandline"
	"github.com/cdsap/daemonitor/cored/internal/heap"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/observe"
	"github.com/cdsap/daemonitor/cored/internal/platform"
	"github.com/cdsap/daemonitor/cored/internal/ptr"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/process"
)

type pendingJVM struct {
	idx     int
	proc    *process.Process
	pid     int32
	startMs int64
}

var (
	gradleDaemon       = regexp.MustCompile(`org\.gradle\.launcher\.daemon\.bootstrap\.GradleDaemon|GradleDaemon`)
	kotlinDaemon       = regexp.MustCompile(`org\.jetbrains\.kotlin\.daemon|KotlinCompileDaemon`)
	kotlinToolchain    = regexp.MustCompile(`org\.jetbrains\.amper\.cli\.MainKt`)
	gradleWorker       = regexp.MustCompile(`worker\.org\.gradle\.process\.internal\.worker\.GradleWorkerMain|org\.gradle\.process\.internal\.worker\.GradleWorkerMain`)
	gradleTestExecutor = regexp.MustCompile(`Gradle Test Executor`)
	gradleWorkerDaemon = regexp.MustCompile(`Gradle Worker Daemon`)
	wrapper            = regexp.MustCompile(`org\.gradle\.wrapper\.GradleWrapperMain|gradle-wrapper\.jar|org\.gradle\.appname=gradlew|(^|[\s/])gradlew(\s|$)`)
	javaBin            = regexp.MustCompile(`(^|[\s/])java(\s|$)`)
	gradleRuntime      = regexp.MustCompile(`(-Dorg\.gradle\.|org\.gradle\.(launcher|process|tooling|internal|api|workers)\.|GradleWorkerMain)`)
	// Bazel 9.x server argv: -jar …/A-server.jar plus --product_name=Bazel and/or --output_base=.
	// Unix (/) and Windows (\) separators; optional closing quote on the jar token.
	bazelServerJar = regexp.MustCompile(`(^|[\s/\\])A-server\.jar["']?(?:\s|$)`)
	// Require end-of-token after Bazel so --product_name=Bazelisk does not match.
	bazelServerMarker = regexp.MustCompile(`--product_name=Bazel(?:\s|$)|--output_base=`)
	bazelWorkspaceDir = commandline.QuotedFlag("--workspace_directory")
	// Test-action markers (Java/Kotlin/Go/iOS probes): BazelTestRunner / -Dbazel.test_suite= ;
	// tools/test/test-setup.sh (also on process-wrapper argv). Native/iOS runfiles leaves use
	// sandbox+.runfiles only when the parent is already BAZEL_TEST (see PromoteBazelNativeTest).
	bazelTestRunner = regexp.MustCompile(`com\.google\.testing\.junit\.runner\.BazelTestRunner|-Dbazel\.test_suite=`)
	bazelTestSetup  = regexp.MustCompile(`(^|[\s/\\])tools/test/test-setup\.sh(?:\s|$)`)
	bazelSandbox    = regexp.MustCompile(`(^|[\s/\\])(?:darwin|linux|processwrapper)-sandbox(?:/|\\)|(^|[\s/\\])sandbox(?:/|\\)`)
	bazelRunfiles   = regexp.MustCompile(`\.runfiles(?:/|\\)`)
	// Persistent workers (JavaBuilder / Kotlin / Swift), not the test process.
	bazelPersistentWorker = regexp.MustCompile(`--persistent_worker(?:\s|$)`)
	bazelWorkerMarker     = regexp.MustCompile(`JavaBuilder_deploy\.jar|io\.bazel\.|rules_kotlin|rules_swift|_bazel_|external/rules_java`)
)

type priorCPU struct {
	userSeconds   float64
	systemSeconds float64
	totalSeconds  float64
	wallClock     time.Time
}

// incarnationKey identifies a process incarnation for counter series (CPU deltas).
// PID alone is insufficient because operating systems reuse PIDs.
type incarnationKey struct {
	pid          int32
	createTimeMs int64
}

func cpuUsage(now time.Time, cpus int, current priorCPU, prior priorCPU, ok bool) (percent, cores *float64) {
	if !ok {
		return nil, nil
	}
	wallSeconds := now.Sub(prior.wallClock).Seconds()
	cpuDelta := current.totalSeconds - prior.totalSeconds
	if wallSeconds <= 0 || cpuDelta < 0 {
		return nil, nil
	}
	used := cpuDelta / wallSeconds
	cores = ptr.Float64(used)
	if cpus > 0 {
		percent = ptr.Float64(used / float64(cpus) * 100.0)
	}
	return percent, cores
}

// Collector lists Gradle-related processes using OS process APIs (gopsutil ≈ OSHI).
type Collector struct {
	mu                    sync.Mutex
	jvmMu                 sync.Mutex
	jvmStates             map[incarnationKey]*jvmState
	jvmQueues             [2][]jvmTask
	jvmActive             [2]int
	jvmWG                 sync.WaitGroup
	jvmClosed             bool
	jvmRunning            map[jvmFamilyKey]bool
	priors                map[incarnationKey]priorCPU
	proportional          map[int32]int64
	proportionalValues    map[int32]*int64
	proportionalSampledAt map[int32]*int64
	cpus                  int
	HostID                string
	Heap                  *heap.Prober
	Platform              platform.PlatformCollector
	Observe               *observe.Metrics
	Cadences              observe.Cadences
	ProbeConcurrency      int
	PollInterval          time.Duration
	lastSnapshotTime      time.Time
	cachedHost            platform.HostMetrics
	cachedHostAt          time.Time
	// BazelClientObserved inspects Pass 0 argv before JVM probes can delay discovery.
	BazelClientObserved func(context.Context, *process.Process, string, int64)
}

func NewCollector() *Collector {
	n, err := cpu.Counts(true)
	if err != nil || n <= 0 {
		n = runtime.NumCPU()
	}
	cadences := observe.DefaultCadences()
	prober := heap.NewProber()
	prober.EnableAdvancedTelemetry = true
	prober.TargetJDKDir = bazelTargetJDKDir
	return &Collector{
		priors:                make(map[incarnationKey]priorCPU),
		proportional:          make(map[int32]int64),
		proportionalValues:    make(map[int32]*int64),
		proportionalSampledAt: make(map[int32]*int64),
		cpus:                  n,
		HostID:                platform.LocalHostID(),
		Heap:                  prober,
		Platform:              platform.New(),
		Observe:               &observe.Metrics{},
		Cadences:              cadences,
		ProbeConcurrency:      observe.DefaultJVMProbeConcurrency,
		PollInterval:          cadences.ProcessOS,
	}
}

// Capabilities returns the OS platform metric support matrix.
func (c *Collector) Capabilities() []platform.MetricCapability {
	if c == nil || c.Platform == nil {
		return nil
	}
	return c.Platform.Capabilities()
}

// HostMetrics returns a host-level sample from the platform adapter.
func (c *Collector) HostMetrics(ctx context.Context) platform.HostMetrics {
	if c == nil || c.Platform == nil {
		return platform.HostMetrics{}
	}
	host := c.Platform.CollectHost(ctx)
	c.mu.Lock()
	c.cachedHost = host
	c.cachedHostAt = time.Now()
	c.mu.Unlock()
	return host
}

func (c *Collector) hostSnapshot(ctx context.Context, now time.Time) platform.HostMetrics {
	if c == nil || c.Platform == nil {
		return platform.HostMetrics{}
	}
	ttl := c.Cadences.Host
	if ttl <= 0 {
		ttl = observe.DefaultCadences().Host
	}
	c.mu.Lock()
	if !c.cachedHostAt.IsZero() && now.Sub(c.cachedHostAt) < ttl {
		host := c.cachedHost
		c.mu.Unlock()
		return host
	}
	c.mu.Unlock()
	host := c.Platform.CollectHost(ctx)
	c.mu.Lock()
	c.cachedHost = host
	c.cachedHostAt = now
	c.mu.Unlock()
	return host
}

func (c *Collector) Snapshot(ctx context.Context) (model.Snapshot, error) {
	started := time.Now()
	nowTime := started
	now := nowTime.UnixMilli()
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return model.Snapshot{}, err
	}

	seen := make(map[incarnationKey]struct{}, len(pids))
	seenPIDs := make(map[int32]struct{}, len(pids))
	out := make([]model.Process, 0, 8)
	var jvmJobs []pendingJVM
	var hidden []model.Process
	hostID := c.HostID
	if hostID == "" {
		hostID = platform.LocalHostID()
	}

	// Pass 0: index OS ancestry as well as classification, retaining unclassified
	// wrappers so Bazel descendants can find their server through sandbox spines.
	nodes := make(map[int32]processNode, len(pids))
	validated := make(map[int32]bool)
	for _, pid := range pids {
		select {
		case <-ctx.Done():
			return model.Snapshot{}, ctx.Err()
		default:
		}
		p, err := process.NewProcessWithContext(ctx, pid)
		if err != nil {
			continue
		}
		cmdline, err := p.CmdlineWithContext(ctx)
		if err != nil {
			cmdline = ""
		}
		parent, _ := p.PpidWithContext(ctx)
		start, _ := p.CreateTimeWithContext(ctx)
		nodes[pid] = processNode{parent: parent, start: start, kind: Classify(cmdline), cmd: cmdline}
		if c.BazelClientObserved != nil && cmdline != "" {
			c.BazelClientObserved(ctx, p, cmdline, now)
		}
	}

	// Pass 1: discovery + OS metrics only. JVM probes must not delay this path.
	for _, pid := range pids {
		select {
		case <-ctx.Done():
			return model.Snapshot{}, ctx.Err()
		default:
		}

		p, err := process.NewProcessWithContext(ctx, pid)
		if err != nil {
			continue
		}
		cmdline, err := p.CmdlineWithContext(ctx)
		if err != nil {
			cmdline = ""
		}
		node, indexed := nodes[pid]
		startMs, _ := p.CreateTimeWithContext(ctx)
		parentPID, _ := p.PpidWithContext(ctx)
		// Do not transfer Pass 0 classification/ownership to a reused PID.
		if !indexed || startMs != node.start || parentPID != node.parent {
			continue
		}
		kind := Classify(cmdline)
		node.cmd = cmdline
		nodes[pid] = node
		owner := bazelOwner(pid, nodes)
		if owner != 0 && !validBazelChain(ctx, pid, owner, nodes, validated) {
			owner = 0
		}
		if kind == "" && owner != 0 {
			kind = PromoteBazelNativeTest(cmdline, bazelTestAncestor(pid, nodes))
		}
		hasXcodeAncestor := false
		if owner == 0 {
			hasXcodeAncestor = xcodeAnchorAncestor(pid, nodes)
			if kind == "" && hasXcodeAncestor {
				kind = ClassifyXcodeChild(cmdline)
			}
		}
		if kind == "" {
			if owner != 0 {
				sample := c.sampleBazelDescendant(ctx, p, owner, startMs, nowTime, seen)
				sample.OwnerStartTimeMs = nodes[owner].start
				hidden = append(hidden, sample)
			}
			continue
		}
		seenPIDs[pid] = struct{}{}

		executable := ""
		if NeedsExecutableForClassification(kind) {
			executable, _ = p.ExeWithContext(ctx)
		}
		ownership := OwnershipInfo{
			BazelOwnerPID:     owner,
			HasXcodeAncestor:  hasXcodeAncestor,
		}
		if owner == 0 {
			ownership.HasAmperAncestor = amperAnchorAncestor(pid, nodes)
			if !ownership.HasAmperAncestor {
				ownership.HasGradleAncestor = gradleAnchorAncestor(pid, nodes)
			}
		}
		cls := ClassifyProcess(kind, cmdline, executable, ownership)

		platMetrics := platform.ProcessPlatformMetrics{}
		if c.Platform != nil {
			platMetrics = c.Platform.CollectProcess(ctx, platform.ProcessIdentity{
				PID:          pid,
				CreateTimeMs: startMs,
				HostID:       hostID,
			})
			if platMetrics.Identity.CreateTimeMs > 0 {
				if startMs > 0 && startMs != platMetrics.Identity.CreateTimeMs {
					continue
				}
				startMs = platMetrics.Identity.CreateTimeMs
			}
		}
		osMetrics := osMetricsFromPlatform(platMetrics)
		rssMB := int64(0)
		if platMetrics.ResidentBytes.Value != nil {
			rssMB = *platMetrics.ResidentBytes.Value / (1024 * 1024)
		}

		platformMem := platformMemory{
			privateCommittedBytes:  platMetrics.PrivateCommittedBytes.Value,
			proportionalBytes:      platMetrics.ProportionalBytes.Value,
			physicalFootprintBytes: platMetrics.PhysicalFootprintBytes.Value,
			peakResidentBytes:      platMetrics.PeakResidentBytes.Value,
		}
		if platMetrics.ProportionalBytes.SampledAtMs > 0 {
			sampled := platMetrics.ProportionalBytes.SampledAtMs
			platformMem.proportionalSampledAt = &sampled
		}
		c.mu.Lock()
		lastProportional := c.proportional[pid]
		c.mu.Unlock()
		if metrics, err := collectPlatformMemory(pid, shouldSampleProportional(now, lastProportional), now); err == nil {
			if metrics.privateCommittedBytes != nil {
				platformMem.privateCommittedBytes = metrics.privateCommittedBytes
			}
			if metrics.physicalFootprintBytes != nil {
				platformMem.physicalFootprintBytes = metrics.physicalFootprintBytes
			}
			if metrics.peakResidentBytes != nil {
				platformMem.peakResidentBytes = metrics.peakResidentBytes
			}
			if metrics.proportionalSampledAt != nil {
				platformMem.proportionalBytes = metrics.proportionalBytes
				platformMem.proportionalSampledAt = metrics.proportionalSampledAt
				c.mu.Lock()
				c.proportional[pid] = *metrics.proportionalSampledAt
				c.proportionalValues[pid] = metrics.proportionalBytes
				c.proportionalSampledAt[pid] = metrics.proportionalSampledAt
				c.mu.Unlock()
			}
		}
		if platformMem.proportionalBytes == nil {
			c.mu.Lock()
			platformMem.proportionalBytes = c.proportionalValues[pid]
			platformMem.proportionalSampledAt = c.proportionalSampledAt[pid]
			c.mu.Unlock()
		}

		var cpuPct, cpuCoresUsed *float64
		var cpuUserSeconds, cpuSystemSeconds, cpuTotalSeconds *float64
		if platMetrics.CPUUserSecondsTotal.Value != nil || platMetrics.CPUSystemSecondsTotal.Value != nil || platMetrics.CPUTotalSecondsTotal.Value != nil {
			userSeconds := 0.0
			systemSeconds := 0.0
			if platMetrics.CPUUserSecondsTotal.Value != nil {
				userSeconds = *platMetrics.CPUUserSecondsTotal.Value
			}
			if platMetrics.CPUSystemSecondsTotal.Value != nil {
				systemSeconds = *platMetrics.CPUSystemSecondsTotal.Value
			}
			totalSeconds := userSeconds + systemSeconds
			if platMetrics.CPUTotalSecondsTotal.Value != nil {
				totalSeconds = *platMetrics.CPUTotalSecondsTotal.Value
			}
			if startMs > 0 {
				key := incarnationKey{pid: pid, createTimeMs: startMs}
				seen[key] = struct{}{}
				c.mu.Lock()
				prior, ok := c.priors[key]
				c.mu.Unlock()
				monotonic := !ok || (userSeconds >= prior.userSeconds && systemSeconds >= prior.systemSeconds && totalSeconds >= prior.totalSeconds)
				if monotonic {
					cpuUserSeconds = ptr.Float64(userSeconds)
					cpuSystemSeconds = ptr.Float64(systemSeconds)
					cpuTotalSeconds = ptr.Float64(totalSeconds)
					cpuPct, cpuCoresUsed = cpuUsage(nowTime, c.cpus, priorCPU{
						userSeconds: userSeconds, systemSeconds: systemSeconds, totalSeconds: totalSeconds,
						wallClock: nowTime,
					}, prior, ok)
					c.mu.Lock()
					c.priors[key] = priorCPU{
						userSeconds: userSeconds, systemSeconds: systemSeconds,
						totalSeconds: totalSeconds, wallClock: nowTime,
					}
					c.mu.Unlock()
				}
			} else {
				cpuUserSeconds = ptr.Float64(userSeconds)
				cpuSystemSeconds = ptr.Float64(systemSeconds)
				cpuTotalSeconds = ptr.Float64(totalSeconds)
			}
		}

		name, _ := p.NameWithContext(ctx)
		status := "RUNNING"
		if statuses, err := p.StatusWithContext(ctx); err == nil && len(statuses) > 0 {
			status = statuses[0]
		}

		var cwd *string
		if dir, err := p.CwdWithContext(ctx); err == nil && dir != "" {
			cwd = &dir
		}
		var project *string
		var bazelOutputBase, bazelInstallBase string
		switch {
		case kind == "BAZEL_SERVER":
			if argv, err := p.CmdlineSliceWithContext(ctx); err == nil {
				bazelOutputBase, bazelInstallBase = BazelDirectories(argv)
			}
			if ws := BazelWorkspaceDirectory(cmdline); ws != "" {
				project = &ws
			} else if cwd != nil {
				project = cwd
			}
		case kind == "GRADLE_WRAPPER" && cwd != nil:
			project = cwd
		case kind == "KOTLIN_TOOLCHAIN" && cwd != nil:
			// Toolchain CLI has no --workspace_directory=; cwd is the project root.
			project = cwd
		case kind == TypeXcodeBuild:
			project = ExtractXcodeProjectPath(cmdline, cwd)
		}

		var jvm JVMArgs
		if cls.Runtime == model.RuntimeJVM {
			jvm = ParseJVMArgs(cmdline)
		}
		idx := len(out)
		out = append(out, model.Process{
			PID:              pid,
			ParentPID:        parentPID,
			OwnerPID:         owner,
			OwnerStartTimeMs: nodes[owner].start,
			Type:             kind,
			BuildSystem:      cls.BuildSystem,
			Runtime:          cls.Runtime,
			Toolchain:        cls.Toolchain,
			Name:             name,
			CommandLine:      RedactCommandLine(cmdline),
			WorkingDirectory: cwd,
			ProjectPath:      project,
			BazelOutputBase:  bazelOutputBase,
			BazelInstallBase: bazelInstallBase,
			RSSMemoryMB:      rssMB,
			VirtualMemoryMB:  osMetrics.virtualMemoryMB, SwapMemoryMB: osMetrics.swapMemoryMB,
			ResidentBytes: platMetrics.ResidentBytes.Value,
			VirtualBytes:  osMetrics.virtualBytes, SwapBytes: osMetrics.swapBytes,
			PrivateCommittedBytes: platformMem.privateCommittedBytes,
			ProportionalBytes:     platformMem.proportionalBytes, ProportionalSampledAtMs: platformMem.proportionalSampledAt,
			PhysicalFootprintBytes: platformMem.physicalFootprintBytes, PeakResidentBytes: platformMem.peakResidentBytes,
			ThreadCount: osMetrics.threadCount, ReadBytes: osMetrics.readBytes, WriteBytes: osMetrics.writeBytes,
			DiskReadBytes: osMetrics.diskReadBytes, DiskWriteBytes: osMetrics.diskWriteBytes,
			ReadOperations: osMetrics.readOperations, WriteOperations: osMetrics.writeOperations,
			MinorPageFaults: osMetrics.minorPageFaults, MajorPageFaults: osMetrics.majorPageFaults,
			VoluntaryContextSwitches:   osMetrics.voluntaryContextSwitches,
			InvoluntaryContextSwitches: osMetrics.involuntaryContextSwitches,
			OpenFileDescriptors:        osMetrics.openFileDescriptors,
			CPUPercent:                 cpuPct,
			CPUUserSecondsTotal:        cpuUserSeconds,
			CPUSystemSecondsTotal:      cpuSystemSeconds,
			CPUTotalSecondsTotal:       cpuTotalSeconds,
			CPUCoresUsed:               cpuCoresUsed,
			LogicalProcessorCount:      ptr.Int64(int64(c.cpus)),
			MaxHeapMB:                  jvm.MaxHeapMB,
			MinHeapMB:                  jvm.MinHeapMB,
			GC:                         jvm.GC,
			StartTimeMs:                startMs,
			Status:                     status,
			Automated:                  IsNonInteractive(cmdline),
			SampledAtMs:                now,
			ResourceScope:              platMetrics.ResourceScope,
			Resource:                   platMetrics.Resource,
		})
		if ShouldProbeLiveHeapForProcess(kind, cls.Runtime, executable) {
			jvmJobs = append(jvmJobs, pendingJVM{idx: idx, proc: p, pid: pid, startMs: startMs})
		}
	}

	applyBazelRollups(out, hidden, nodes)

	// Poll duration covers OS discovery only so self-telemetry matches probe isolation.
	if c.Observe != nil {
		c.Observe.ObservePoll(time.Since(started), c.PollInterval)
	}

	// Pass 2: merge completed JVM samples and enqueue due work without waiting.
	c.applyJVMProbes(ctx, now, out, jvmJobs)

	c.mu.Lock()
	c.lastSnapshotTime = nowTime
	for key := range c.priors {
		if _, ok := seen[key]; !ok {
			delete(c.priors, key)
		}
	}
	for pid := range c.proportional {
		if _, ok := seenPIDs[pid]; !ok {
			delete(c.proportional, pid)
			delete(c.proportionalValues, pid)
			delete(c.proportionalSampledAt, pid)
		}
	}
	c.mu.Unlock()

	if c.Heap != nil {
		c.Heap.EvictMissing(seenPIDs)
	}

	host := c.hostSnapshot(ctx, nowTime)
	return model.Snapshot{SampledAtMs: now, Host: host, Processes: out}, nil
}

func rawValue(v heap.RawValue) model.JVMRawValue {
	return model.JVMRawValue{Value: v.Value, Unit: v.Unit}
}

func memoryPools(pools []heap.MemoryPool) []model.JVMMemoryPool {
	if len(pools) == 0 {
		return nil
	}
	out := make([]model.JVMMemoryPool, 0, len(pools))
	for _, p := range pools {
		pool := model.JVMMemoryPool{Name: p.Name, Source: p.Source, Used: rawValue(p.Used), Committed: rawValue(p.Committed), Max: rawValue(p.Max)}
		if p.Peak != nil {
			peak := rawValue(*p.Peak)
			pool.Peak = &peak
		}
		out = append(out, pool)
	}
	return out
}

func jitMetrics(m *heap.JITMetrics) *model.JITMetrics {
	if m == nil {
		return nil
	}
	return &model.JITMetrics{CompiledCount: m.CompiledCount, FailedCount: m.FailedCount, InvalidCount: m.InvalidCount, CompilationTimeSeconds: m.CompilationTimeSeconds}
}

func classMetrics(m *heap.ClassMetrics) *model.ClassMetrics {
	if m == nil {
		return nil
	}
	return &model.ClassMetrics{LoadedClasses: m.LoadedClasses, UnloadedClasses: m.UnloadedClasses, LoadedClassesTotal: m.LoadedClassesTotal, ClassTimeSeconds: m.ClassTimeSeconds}
}

func safepointMetrics(m *heap.SafepointMetrics) *model.SafepointMetrics {
	if m == nil {
		return nil
	}
	return &model.SafepointMetrics{SafepointCount: m.SafepointCount, SafepointTimeNs: m.SafepointTimeNs, SafepointSyncTimeNs: m.SafepointSyncTimeNs, ApplicationTimeNs: m.ApplicationTimeNs}
}

func (c *Collector) applyJVMProbes(ctx context.Context, now int64, out []model.Process, jobs []pendingJVM) {
	samples := c.scheduleJVM(ctx, time.UnixMilli(now), jobs)
	for _, job := range jobs {
		result := samples[incarnationKey{job.pid, job.startMs}]
		proc := &out[job.idx]
		var measurementTimes map[string]int64
		mergeTimes := func(src map[string]int64) {
			for k, v := range src {
				if v <= 0 {
					continue
				}
				if measurementTimes == nil {
					measurementTimes = make(map[string]int64, len(src))
				}
				measurementTimes[k] = v
			}
		}
		jvmMetrics, probeFailure, sampledAt := result.heap.sample, result.heap.failure, result.heap.at
		if sampledAt != 0 {
			usedMB, committedMB, maxMB, heapSampledAt, heapAvail := liveHeapFieldsFromSample(jvmMetrics, probeFailure)
			if result.heap.flags != nil {
				flags := *result.heap.flags
				proc.JVMFlags = &flags
			}
			if proc.GC == nil {
				proc.GC = jvmMetrics.GC
			}
			proc.HeapUsedMB = usedMB
			proc.HeapCommittedMB = committedMB
			proc.HeapMaxMB = maxMB
			proc.HeapSampledAtMs = heapSampledAt
			if probeFailure == "" {
				mergeTimes(jvmMetrics.MeasurementTimes)
			}
			proc.HeapAvailable = heapAvail
			proc.MetaspaceUsedMB = jvmMetrics.MetaspaceUsedMB
			proc.MetaspaceCommittedMB = jvmMetrics.MetaspaceCommittedMB
			proc.YoungGCCount = jvmMetrics.YoungGCCount
			proc.YoungGCTimeMs = jvmMetrics.YoungGCTimeMs
			proc.YoungGCTimeSeconds = jvmMetrics.YoungGCTimeSeconds
			proc.FullGCTimeSeconds = jvmMetrics.FullGCTimeSeconds
			proc.ConcurrentGCTimeSeconds = jvmMetrics.ConcurrentGCTimeSeconds
			proc.TotalGCTimeSeconds = jvmMetrics.TotalGCTimeSeconds
			proc.OldGCCount = jvmMetrics.OldGCCount
			proc.OldGCTimeMs = jvmMetrics.OldGCTimeMs
			proc.FullGCCount = jvmMetrics.FullGCCount
			proc.ConcurrentGCCount = jvmMetrics.ConcurrentGCCount
			proc.TotalGCCount = jvmMetrics.TotalGCCount
			proc.MemoryPools = memoryPools(jvmMetrics.MemoryPools)
			proc.JavaVersion = jvmMetrics.JavaVersion
			proc.JavaRuntimeVersion = jvmMetrics.JavaRuntimeVersion
			proc.JavaVendor = jvmMetrics.JavaVendor
			proc.JavaVMName = jvmMetrics.JavaVMName
			proc.JavaVMVersion = jvmMetrics.JavaVMVersion
			proc.OSName = jvmMetrics.OSName
			proc.OSArch = jvmMetrics.OSArch
			proc.ActiveProcessorCount = jvmMetrics.ActiveProcessorCount
			proc.HeapProbeDiagnostics = probeDiagnostics(jvmMetrics.Diagnostics, probeFailure)
		}
		if result.advanced.at != 0 {
			sample := result.advanced.sample
			proc.JVMAdvancedSampledAtMs = ptr.Int64(result.advanced.at)
			proc.CodeCache = memoryPools(sample.CodeCache)
			proc.JIT = jitMetrics(sample.JIT)
			proc.Classes = classMetrics(sample.Classes)
			proc.Safepoints = safepointMetrics(sample.Safepoints)
			mergeTimes(sample.MeasurementTimes)
			proc.HeapProbeDiagnostics = append(proc.HeapProbeDiagnostics, probeDiagnostics(sample.Diagnostics, result.advanced.failure)...)
		}
		proc.JVMMeasurementTimes = measurementTimes
	}
}

// ShouldProbeLiveHeap covers JVM processes that carry Gradle or Bazel work.
// Bazel workers and tests include native binaries and wrappers, so those kinds
// require a Java executable rather than just a Java marker in their arguments.
func ShouldProbeLiveHeap(kind, executable string) bool {
	rt := ClassifyRuntime(kind, "", executable)
	return ShouldProbeLiveHeapForProcess(kind, rt, executable)
}

type osMetrics struct {
	virtualMemoryMB, swapMemoryMB, threadCount             *int64
	virtualBytes, swapBytes                                *int64
	readBytes, writeBytes, diskReadBytes, diskWriteBytes   *int64
	readOperations, writeOperations                        *int64
	minorPageFaults, majorPageFaults                       *int64
	voluntaryContextSwitches, involuntaryContextSwitches   *int64
	openFileDescriptors                                    *int64
}

func osMetricsFromPlatform(pm platform.ProcessPlatformMetrics) osMetrics {
	m := osMetrics{}
	if pm.VirtualBytes.Value != nil {
		m.virtualMemoryMB = ptr.Int64(*pm.VirtualBytes.Value / (1024 * 1024))
		m.virtualBytes = pm.VirtualBytes.Value
	}
	if pm.SwapBytes.Value != nil {
		m.swapMemoryMB = ptr.Int64(*pm.SwapBytes.Value / (1024 * 1024))
		m.swapBytes = pm.SwapBytes.Value
	}
	m.threadCount = pm.ThreadCount.Value
	m.readBytes = pm.LogicalReadBytesTotal.Value
	m.writeBytes = pm.LogicalWriteBytesTotal.Value
	m.diskReadBytes = pm.DiskReadBytesTotal.Value
	m.diskWriteBytes = pm.DiskWriteBytesTotal.Value
	m.readOperations = pm.ReadOperationsTotal.Value
	m.writeOperations = pm.WriteOperationsTotal.Value
	m.minorPageFaults = pm.MinorPageFaultsTotal.Value
	m.majorPageFaults = pm.MajorPageFaultsTotal.Value
	m.voluntaryContextSwitches = pm.VoluntaryContextSwitchesTotal.Value
	m.involuntaryContextSwitches = pm.InvoluntaryContextSwitchesTotal.Value
	m.openFileDescriptors = pm.OpenDescriptorsCount.Value
	return m
}

func liveHeapFieldsFromSample(sample heap.Sample, probeFailure string) (used, committed, max, sampledAt *int64, available bool) {
	if probeFailure != "" {
		return nil, nil, nil, nil, false
	}
	if sampled := sample.MeasurementTimes["heap"]; sampled > 0 {
		sampledAt = &sampled
	}
	u := sample.UsedMB
	c := sample.CommittedMB
	if sample.MaxMB != nil {
		m := *sample.MaxMB
		max = &m
	}
	return &u, &c, max, sampledAt, true
}

func probeDiagnostics(diagnostics []heap.Diagnostic, terminalFailure string) []model.ProbeDiagnostic {
	if terminalFailure != "" {
		diagnostics = append(diagnostics, heap.Diagnostic{Tool: "probe", Operation: "live_heap", Category: terminalFailure})
	}
	if len(diagnostics) == 0 {
		return nil
	}
	out := make([]model.ProbeDiagnostic, 0, len(diagnostics))
	for _, d := range diagnostics {
		out = append(out, model.ProbeDiagnostic{Tool: d.Tool, Operation: d.Operation, Category: d.Category})
	}
	return out
}

func sameUID(ctx context.Context, proc *process.Process) bool {
	self := os.Getuid()
	if self < 0 {
		// Windows / unsupported: let the tool probe fail rather than skip everyone.
		return true
	}
	uids, err := proc.UidsWithContext(ctx)
	if err != nil || len(uids) == 0 {
		return true
	}
	return int(uids[0]) == self
}

// Classify mirrors Kotlin GradleProcessClassifier, plus Bazel server / test / worker recognition.
func Classify(commandLine string) string {
	switch {
	case gradleDaemon.MatchString(commandLine):
		return "GRADLE_DAEMON"
	case kotlinToolchain.MatchString(commandLine):
		return "KOTLIN_TOOLCHAIN"
	case bazelServerJar.MatchString(commandLine) && bazelServerMarker.MatchString(commandLine):
		return "BAZEL_SERVER"
	case isBazelTest(commandLine):
		return "BAZEL_TEST"
	case isBazelWorker(commandLine):
		return "BAZEL_WORKER"
	case kotlinDaemon.MatchString(commandLine):
		return "KOTLIN_DAEMON"
	case gradleWorker.MatchString(commandLine):
		switch {
		case gradleTestExecutor.MatchString(commandLine):
			return "TEST_WORKER"
		case gradleWorkerDaemon.MatchString(commandLine):
			return "GRADLE_WORKER"
		default:
			return "UNKNOWN_GRADLE_WORKER"
		}
	case wrapper.MatchString(commandLine):
		return "GRADLE_WRAPPER"
	case javaBin.MatchString(commandLine) && gradleRuntime.MatchString(commandLine):
		return "JAVA_GRADLE_RELATED"
	default:
		return ClassifyXcode(commandLine)
	}
}

func isBazelTest(commandLine string) bool {
	return bazelTestRunner.MatchString(commandLine) || bazelTestSetup.MatchString(commandLine)
}

// IsBazelNativeTestCandidate is the argv half of a native Bazel test leaf (sandbox +
// .runfiles, not a persistent worker). Must be paired with a BAZEL_TEST parent.
func IsBazelNativeTestCandidate(commandLine string) bool {
	return !bazelPersistentWorker.MatchString(commandLine) &&
		bazelSandbox.MatchString(commandLine) &&
		bazelRunfiles.MatchString(commandLine)
}

// PromoteBazelNativeTest returns BAZEL_TEST when cmdline looks like a sandboxed
// runfiles test binary and its parent is already classified as BAZEL_TEST
// (typically tools/test/test-setup.sh). Argv alone is not enough.
func PromoteBazelNativeTest(commandLine, parentKind string) string {
	if parentKind == "BAZEL_TEST" && IsBazelNativeTestCandidate(commandLine) {
		return "BAZEL_TEST"
	}
	return ""
}

func isBazelWorker(commandLine string) bool {
	return bazelPersistentWorker.MatchString(commandLine) && bazelWorkerMarker.MatchString(commandLine)
}

// BazelWorkspaceDirectory returns --workspace_directory= from a Bazel server argv.
func BazelWorkspaceDirectory(commandLine string) string {
	return commandline.FlagValue(bazelWorkspaceDir.FindStringSubmatch(commandLine))
}

// BazelDirectories extracts server directory flags from argv without splitting
// paths containing spaces or interpreting platform-specific path separators.
func BazelDirectories(argv []string) (outputBase, installBase string) {
	for _, arg := range argv {
		if value, ok := strings.CutPrefix(arg, "--output_base="); ok {
			outputBase = value
		}
		if value, ok := strings.CutPrefix(arg, "--install_base="); ok {
			installBase = value
		}
	}
	return
}

func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }
