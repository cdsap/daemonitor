package client

import (
	"context"
	"net/url"
	"strconv"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

// Timeline uses the same evidence endpoint for local and forwarded connections.
func (c *Client) Timeline(ctx context.Context, q model.TimelineQuery) (model.Timeline, error) {
	var result model.Timeline
	if err := q.Validate(); err != nil {
		return result, err
	}
	v := url.Values{"schema_version": {"1"}, "host_id": {q.HostID}, "since_ms": {strconv.FormatInt(q.SinceMs, 10)}, "until_ms": {strconv.FormatInt(q.UntilMs, 10)}, "limit": {strconv.Itoa(q.Limit)}}
	for k, value := range map[string]string{"instance_id": q.InstanceID, "session_id": q.SessionID, "role": q.Role, "ecosystem": q.Ecosystem} {
		if value != "" {
			v.Set(k, value)
		}
	}
	err := c.getJSON(ctx, "/v1/processes/timeline?"+v.Encode(), &result)
	return result, err
}
