package command

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/analysis"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/render"
)

func runDiagnose(ctx context.Context, c *client.Client, opts Options, stdout, stderr io.Writer) int {
	if opts.PID <= 0 || opts.PID > 1<<31-1 {
		fmt.Fprintln(stderr, "daemonitor-cli: diagnose requires --pid")
		return 2
	}
	if opts.Output == "csv" {
		fmt.Fprintln(stderr, "daemonitor-cli: format csv is not supported for diagnose (supported: plain, json, jsonl)")
		return 2
	}
	limit := diagnoseSampleLimit(opts)
	if limit < 1 || limit > analysis.MaxEvidenceSamples {
		fmt.Fprintf(stderr, "daemonitor-cli: diagnose --limit must be 1..%d\n", analysis.MaxEvidenceSamples)
		return 2
	}
	window := opts.Since
	if window == 0 {
		window = 30 * time.Minute
	}
	if window > 30*time.Minute {
		fmt.Fprintln(stderr, "daemonitor-cli: diagnose --since must be at most 30m")
		return 2
	}
	health, err := c.Health(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
		return 1
	}
	since, until := client.CoreWindow(client.CoreClock(health), window)
	if health.HostID == "" {
		fmt.Fprintln(stderr, "daemonitor-cli: core health has no host_id")
		return 1
	}
	create := opts.StartTimeMs
	if create == 0 {
		snap, err := c.Processes(ctx)
		if err != nil {
			fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
			return 1
		}
		create, err = selectCreateTime(snap.Processes, opts.PID)
		if err != nil {
			fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
			return 2
		}
	}
	report, err := c.Diagnostics(ctx, client.DiagnosticsQuery{
		HostID: health.HostID, PID: int32(opts.PID), CreateTimeMs: create,
		SinceMs: since, UntilMs: until, Limit: limit,
	})
	if err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
		return 1
	}
	if err := writeDiagnostics(stdout, opts.PID, create, report, opts.Output); err != nil {
		fmt.Fprintf(stderr, "daemonitor-cli: %v\n", err)
		return 1
	}
	return 0
}

func diagnoseSampleLimit(opts Options) int {
	if opts.Limit == 0 {
		return analysis.MaxEvidenceSamples
	}
	return opts.Limit
}

func diagnoseWindow(opts Options, now time.Time) (int64, int64, error) {
	window := opts.Since
	if window == 0 {
		window = 30 * time.Minute
	}
	if window > 30*time.Minute {
		return 0, 0, fmt.Errorf("diagnose --since must be at most 30m")
	}
	until := now.UnixMilli()
	since := now.Add(-window).UnixMilli()
	if since <= 0 || until <= since {
		return 0, 0, fmt.Errorf("diagnose window is empty")
	}
	return since, until, nil
}

// selectCreateTime uses the live snapshot only when the caller did not pass a create time.
// Zero matches and several matches both require --start-time-ms. An explicit create time is not checked here.
func selectCreateTime(processes []model.Process, pid int64) (int64, error) {
	var matches []int64
	for _, process := range processes {
		if int64(process.PID) == pid && process.StartTimeMs > 0 {
			matches = append(matches, process.StartTimeMs)
		}
	}
	switch len(matches) {
	case 0:
		return 0, fmt.Errorf("pid %d has no live incarnation; pass --start-time-ms", pid)
	case 1:
		return matches[0], nil
	default:
		return 0, fmt.Errorf("pid %d matches %d live incarnations; pass --start-time-ms", pid, len(matches))
	}
}

func writeDiagnostics(w io.Writer, pid, createTimeMs int64, report analysis.DiagnosticsResponse, output string) error {
	if report.Diagnostics == nil {
		report.Diagnostics = []analysis.Diagnostic{}
	}
	switch output {
	case "plain":
		fmt.Fprintf(w, "pid=%d create_time_ms=%d\n", pid, createTimeMs)
		if len(report.Diagnostics) == 0 {
			fmt.Fprintln(w, "No rules ran. This is not a healthy verdict.")
			return nil
		}
		for _, item := range report.Diagnostics {
			fmt.Fprintf(w, "rule=%s assessment=%s severity=%s\n", item.RuleID, item.Assessment, item.Severity)
			if item.Explanation != "" {
				fmt.Fprintf(w, "  %s\n", oneLine(item.Explanation))
			}
			if len(item.Limitations) > 0 {
				fmt.Fprintf(w, "  limitations: %s\n", oneLine(strings.Join(item.Limitations, ", ")))
			}
		}
		return nil
	case "json":
		return render.WriteJSON(w, report)
	case "jsonl":
		if len(report.Diagnostics) == 0 {
			return render.WriteJSONLine(w, map[string]any{
				"schema_version": report.SchemaVersion,
				"diagnostics":    []analysis.Diagnostic{},
				"note":           "No rules ran. This is not a healthy verdict.",
			})
		}
		for _, item := range report.Diagnostics {
			if err := render.WriteJSONLine(w, item); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("format %s is not supported for diagnose (supported: plain, json, jsonl)", output)
	}
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
