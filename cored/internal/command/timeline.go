package command

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/render"
)

func runTimeline(ctx context.Context, c *client.Client, opts Options, stdout, stderr io.Writer) int {
	if opts.PID != 0 {
		fmt.Fprintln(stderr, "timeline requires --instance-id instead of --pid")
		return 1
	}
	host := opts.HostID
	if host == "" {
		h, err := c.Health(ctx)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		host = h.HostID
	}
	until := time.Now().UnixMilli()
	window := opts.Since
	if window == 0 {
		window = 15 * time.Minute
	}
	q := model.TimelineQuery{SchemaVersion: 1, HostID: host, SinceMs: until - window.Milliseconds(), UntilMs: until, Limit: opts.Limit, InstanceID: opts.InstanceID, SessionID: opts.SessionID, Role: opts.Role, Ecosystem: opts.Ecosystem}
	if q.Limit == 0 {
		q.Limit = 500
	}
	result, err := c.Timeline(ctx, q)
	if err == nil {
		err = writeTimeline(stdout, result, opts.Output)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func writeTimeline(w io.Writer, result model.Timeline, format string) error {
	switch format {
	case "json":
		return render.WriteJSON(w, result)
	case "jsonl":
		// Each record retains its window, limitations and identity even when streamed alone.
		for _, l := range result.Lanes {
			row := result
			row.Lanes = []model.ProcessLane{l}
			if err := render.WriteJSONLine(w, row); err != nil {
				return err
			}
		}
		if len(result.Lanes) == 0 {
			return render.WriteJSONLine(w, result)
		}
	case "csv":
		c := csv.NewWriter(w)
		if err := c.Write([]string{"host_id", "instance_id", "pid", "create_time_ms", "role", "ecosystem", "first_observed_ms", "last_observed_ms", "disappearance_detected_ms", "state", "relationships", "events", "since_ms", "until_ms", "limitations"}); err != nil {
			return err
		}
		for _, l := range result.Lanes {
			disappearance := ""
			if l.DisappearanceDetectedMs != nil {
				disappearance = strconv.FormatInt(*l.DisappearanceDetectedMs, 10)
			}
			links := []string{}
			for _, r := range l.Relationships {
				links = append(links, r.SessionID+":"+r.Association)
			}
			events := []string{}
			for _, e := range l.Events {
				events = append(events, fmt.Sprintf("%d:%s", e.TimestampMs, e.EventType))
			}
			if err := c.Write([]string{l.HostID, l.InstanceID, strconv.Itoa(int(l.PID)), strconv.FormatInt(l.CreateTimeMs, 10), l.Role, string(l.Ecosystem), strconv.FormatInt(l.FirstObservedMs, 10), strconv.FormatInt(l.LastObservedMs, 10), disappearance, l.State, strings.Join(links, ";"), strings.Join(events, ";"), strconv.FormatInt(result.Query.SinceMs, 10), strconv.FormatInt(result.Query.UntilMs, 10), strings.Join(result.Limitations, ";")}); err != nil {
				return err
			}
		}
		c.Flush()
		return c.Error()
	default:
		fmt.Fprintln(w, "Process lifecycle timeline (Unix ms); intervals unknown; disappearance is detection, not exit.")
		fmt.Fprintf(w, "Host %s | window %d–%d | state is latest retained evidence\n", result.Query.HostID, result.Query.SinceMs, result.Query.UntilMs)
		for _, l := range result.Lanes {
			fmt.Fprintf(w, "%s | %s | %s | OS created %d | first observed %d | last observed %d", l.HostID, l.InstanceID, l.Role, l.CreateTimeMs, l.FirstObservedMs, l.LastObservedMs)
			fmt.Fprintf(w, " | %s", l.State)
			if l.DisappearanceDetectedMs != nil {
				fmt.Fprintf(w, " | disappearance detected %d", *l.DisappearanceDetectedMs)
			}
			fmt.Fprintln(w)
			for _, r := range l.Relationships {
				fmt.Fprintf(w, "  session %s %s (%s)\n", r.SessionID, r.Association, r.Ecosystem)
			}
			for _, e := range l.Events {
				fmt.Fprintf(w, "  %d %s\n", e.TimestampMs, e.EventType)
			}
		}
	}
	return nil
}
