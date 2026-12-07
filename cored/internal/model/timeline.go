package model

import (
	"fmt"
	"strings"
)

const TimelineMaxWindowMs int64 = 7 * 24 * 60 * 60 * 1000
const TimelineMaxRecords = 5000

// TimelineQuery always selects one explicit host. Instance IDs are never resolved by PID.
type TimelineQuery struct {
	SchemaVersion int    `json:"schema_version"`
	HostID        string `json:"host_id"`
	SinceMs       int64  `json:"since_ms"`
	UntilMs       int64  `json:"until_ms"`
	Limit         int    `json:"limit"`
	InstanceID    string `json:"instance_id,omitempty"`
	SessionID     string `json:"session_id,omitempty"`
	Role          string `json:"role,omitempty"`
	Ecosystem     string `json:"ecosystem,omitempty"`
}

func (q TimelineQuery) Validate() error {
	if q.SchemaVersion != 1 {
		return fmt.Errorf("unsupported timeline schema_version; require 1")
	}
	if strings.TrimSpace(q.HostID) == "" || len(q.HostID) > 256 || len(q.InstanceID) > 512 || len(q.SessionID) > 256 || len(q.Role) > 128 {
		return fmt.Errorf("invalid timeline identity or filter")
	}
	if q.SinceMs <= 0 || q.UntilMs < q.SinceMs || q.UntilMs-q.SinceMs > TimelineMaxWindowMs {
		return fmt.Errorf("timeline requires ordered positive window of at most 7 days")
	}
	if q.Limit < 1 || q.Limit > TimelineMaxRecords {
		return fmt.Errorf("timeline limit must be 1..5000")
	}
	if q.Ecosystem != "" {
		if _, ok := ParseBuildSystemFilter(q.Ecosystem); !ok {
			return fmt.Errorf("invalid timeline ecosystem")
		}
	}
	return nil
}

type TimelineRelationship struct {
	SessionID   string `json:"session_id"`
	Ecosystem   string `json:"ecosystem"`
	Association string `json:"association"`
}

type ProcessLane struct {
	InstanceID              string                 `json:"instance_id"`
	HostID                  string                 `json:"host_id"`
	PID                     int32                  `json:"pid"`
	CreateTimeMs            int64                  `json:"create_time_ms"`
	Role                    string                 `json:"role"`
	Ecosystem               BuildSystem            `json:"ecosystem"`
	FirstObservedMs         int64                  `json:"first_observed_ms"`
	LastObservedMs          int64                  `json:"last_observed_ms"`
	DisappearanceDetectedMs *int64                 `json:"disappearance_detected_ms"`
	State                   string                 `json:"state"`
	Relationships           []TimelineRelationship `json:"relationships"`
	Events                  []ProcessEvent         `json:"events"`
}

type Timeline struct {
	SchemaVersion int           `json:"schema_version"`
	Query         TimelineQuery `json:"query"`
	Lanes         []ProcessLane `json:"lanes"`
	Limitations   []string      `json:"limitations"`
}

type TimelineCapability struct {
	SchemaVersions []int `json:"schema_versions"`
	MaxWindowMs    int64 `json:"max_window_ms"`
	MaxRecords     int   `json:"max_records"`
}
