package sessions

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/cdsap/daemonitor/cored/internal/commandline"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/shirou/gopsutil/v4/process"
)

// Opt in because this starts real Xcode builds and requires a configured Xcode.
func TestNativeXcodeConcurrentProjects(t *testing.T) {
	if os.Getenv("DAEMONITOR_XCODE_NATIVE_TESTS") != "1" {
		t.Skip("set DAEMONITOR_XCODE_NATIVE_TESTS=1 to run native Xcode builds")
	}
	fixture, err := os.ReadFile("testdata/xcode/Probe.xcodeproj/project.pbxproj")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	var commands []*exec.Cmd
	var logs []*bytes.Buffer
	var samples []model.Process
	var sessions []*BuildSession
	for i, name := range []string{"App A", "App B"} {
		dir := filepath.Join(root, name)
		project := filepath.Join(dir, "Probe.xcodeproj")
		if err := os.MkdirAll(project, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, "project.pbxproj"), fixture, 0600); err != nil {
			t.Fatal(err)
		}
		dd := filepath.Join(dir, "DerivedData")
		cmd := exec.CommandContext(ctx, "/usr/bin/xcodebuild", "-project", project, "-scheme", "Probe", "-derivedDataPath", dd, "build")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HOME="+home, "CFFIXED_USER_HOME="+home)
		log := &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, cmd)
		logs = append(logs, log)
		// Ensure each child is reaped even if a later assertion fails.
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		p, err := process.NewProcess(int32(cmd.Process.Pid))
		if err != nil {
			t.Fatal(err)
		}
		start, err := p.CreateTime()
		if err != nil || start <= 0 {
			t.Fatalf("process start unavailable: %v", err)
		}
		argv, err := p.CmdlineSlice()
		if err != nil {
			t.Fatal(err)
		}
		cmdline := commandline.FormatArgs(argv)
		kind := classification.ClassifyXcode(cmdline)
		if kind != classification.TypeXcodeBuild {
			t.Fatalf("build classified as %q", kind)
		}
		projectPath := classification.ExtractXcodeProjectPath(cmdline, &dir)
		if projectPath == nil || *projectPath != project {
			t.Fatalf("project path lost for %s", name)
		}
		samples = append(samples, model.Process{PID: p.Pid, StartTimeMs: start, Type: kind, CommandLine: cmdline, ProjectPath: projectPath})
		mode := []string{"explicit", "passive"}[i]
		sessions = append(sessions, &BuildSession{BuildSessionOpenRequest: BuildSessionOpenRequest{
			SessionID: name, Ecosystem: "xcode", Mode: mode, RootProjectPath: dir, CommandLine: cmdline,
			AnchorPID: p.Pid, AnchorStartTimeMs: start, StartedAtMs: start,
		}})
	}
	// Observe real build services and build-phase shells while both invocations
	// run. Never infer one service owner from its executable or working directory.
	var observed []model.Process
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tick := time.Now().UnixMilli()
		observed = append([]model.Process(nil), samples...)
		pids, err := process.Pids()
		if err != nil {
			t.Fatal(err)
		}
		for _, pid := range pids {
			p, err := process.NewProcess(pid)
			if err != nil {
				continue
			}
			argv, err := p.CmdlineSlice()
			if err != nil {
				continue
			}
			cmdline := commandline.FormatArgs(argv)
			kind := classification.ClassifyXcode(cmdline)
			isScript := strings.Contains(cmdline, root) && len(argv) > 0 && argv[0] == "/bin/sh"
			if kind != classification.TypeXcodeBuildService && !isScript {
				continue
			}
			start, err := p.CreateTime()
			if err != nil || start <= 0 {
				continue
			}
			parent, _ := p.Ppid()
			if isScript {
				// Only an actual Xcode service parent may scope this generic shell.
				ancestor, err := process.NewProcess(parent)
				if err != nil {
					continue
				}
				parentCommand, _ := ancestor.Cmdline()
				if classification.ClassifyXcode(parentCommand) != classification.TypeXcodeBuildService {
					continue
				}
				kind = classification.ClassifyXcodeChild(cmdline)
			}
			observed = append(observed, model.Process{PID: pid, ParentPID: parent, StartTimeMs: start, SampledAtMs: tick, Type: kind, CommandLine: cmdline})
		}
		scripts := 0
		for _, p := range observed {
			if p.Type == classification.TypeXcodeTool {
				scripts++
			}
		}
		if scripts >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	scripts, services := 0, 0
	for _, p := range observed {
		if p.Type == classification.TypeXcodeTool {
			scripts++
		}
		if p.Type == classification.TypeXcodeBuildService {
			services++
		}
	}
	if scripts < 2 || services == 0 {
		t.Fatalf("native evidence missing: scripts=%d services=%d", scripts, services)
	}
	tick := time.Now().UnixMilli()
	for i := range observed {
		observed[i].SampledAtMs = tick
	}
	for i, cmd := range commands {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("native build %d failed: %v\n%s", i, err, logs[i].String())
		}
	}
	for _, s := range sessions {
		summary := summarizeBuildSession(s, time.Now().UnixMilli(), BuildSessionCloseRequest{}, true, observed, sessions, nil)
		anchors, scripts := 0, 0
		for _, p := range summary.Processes {
			switch p.Type {
			case classification.TypeXcodeBuild:
				anchors++
				if p.PID != s.AnchorPID || p.Association != AssociationConfirmed {
					t.Fatalf("%s adopted sibling anchor", s.Mode)
				}
			case classification.TypeXcodeBuildService:
				if p.Association != AssociationAmbiguous {
					t.Fatalf("shared service was confirmed: %+v", p)
				}
			case classification.TypeXcodeTool:
				scripts++
				if p.Association != AssociationConfirmed {
					t.Fatalf("derived-data script was not confirmed: %+v", p)
				}
			}
		}
		if anchors != 1 || scripts != 1 {
			t.Fatalf("%s anchor/script counts=%d/%d", s.Mode, anchors, scripts)
		}
	}
	t.Log("concurrent native Xcode projects with spaces and separate derived-data paths: explicit/passive anchors and scripts stayed separate; shared services stayed ambiguous")
}
