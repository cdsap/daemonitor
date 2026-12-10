# Process instances and lifecycle events

Daemonitor identifies each process incarnation by **host id + PID + OS create time**. PID reuse therefore cannot merge counter priors or instance history.

## Storage (schema v5)

| Table | Role |
|---|---|
| `process_instances` | Durable identity, type, command-line summary, first/last observed, optional `disappeared_at_ms` |
| `process_events` | Bounded lifecycle stream (`schema_version` 1) |

`process_samples` and `builds` are unchanged. Retention purge removes old samples, events, and instances on the same window.

## Events

| `event_type` | When |
|---|---|
| `process.first_observed` | New incarnation appears in a poll |
| `process.disappearance_detected` | Previously alive incarnation missing from a poll (detection time only — no fabricated exit code) |
| `process.configuration_observed` | Command line or process type changes for the same incarnation |

## Local API

`GET /v1/events?since_ms=&limit=` returns:

```json
{
  "schema_version": 1,
  "since_ms": 0,
  "count": 1,
  "events": [
    {
      "schema_version": 1,
      "event_type": "process.first_observed",
      "timestamp_ms": 1793979720000,
      "process_instance_id": "host:8421:1793979000000",
      "pid": 8421,
      "process_type": "KOTLIN_DAEMON",
      "source": "process_poll"
    }
  ]
}
```

CPU percent priors in `poll.Collector` are keyed by `(pid, create_time_ms)`, matching heap probe cache identity.

## Timeline

`GET /v1/lifecycle` returns one lane per incarnation. The lane key is `host_id + pid + create_time_ms`. PID reuse and a different host stay on separate lanes. Samples are stored under the health `host_id`. The OS hostname is not that id.

`create_time_ms` is the OS start. `first_observed_ms` is the first poll that saw the process. `disappearance_detected_at_ms` is the poll that noticed an absence. `exit_time_ms` is always null. A gap between samples is `unknown`; a process that was never observed is omitted.

Required query parameters, each exactly once: `schema_version=1`, `host_id`, `since_ms`, `until_ms`, `limit` (1–500). Optional: `pid`, `create_time_ms`, `process_type`, `ecosystem`, `session`. The window is at most 7 days. More lanes than `limit` is an error.

The query asks SQLite for at most `limit + 1` incarnations. Gap detection keeps the previous sample timestamp and emits an `unknown` interval when the space exceeds the gap threshold. It does not copy the sample history into the response, and it does not turn a long history into an exit time.

A process linked to more than one session is `ambiguous`. Disappearance detection is scoped to the host being observed, so one host's poll does not retire another host's lanes.

`daemonitor-cli lifecycle` prints the same lanes for the connected core's host. The TUI detail pane uses that same client, including when the client is the SSH bridge. The Desktop overview draws the selected incarnation from the local core, and from `GET /v1/lifecycle` on the bridge when a remote host is selected. That remote window uses `process_sampled_at_ms` from the core health read when it is present, and the desktop clock only when the core has no sample time. Exit time stays unknown on every client. A gap is a missing interval. Disappearance is the poll that noticed an absence.

Lane timestamps belong to the core clock. CLI, TUI, and Desktop print `create_time_ms`, `first_observed_ms`, `last_observed_ms`, and `disappearance_detected_at_ms` as the core returned them. Clients do not shift, clamp, or replace those values with the client clock, including when the numbers are far from the machine reading the screen. CLI and TUI request the lifecycle, diagnose, history, metrics, events, and export windows from the core's `process_sampled_at_ms`. `builds --since` uses that same clock. A client clock that is ahead or behind does not move those windows off the core's samples. Those commands keep the client window when health cannot be read.
