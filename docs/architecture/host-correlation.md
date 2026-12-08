# Host correlation

## Decision

Live-only correlation. Daemonitor does not store a host-history table, and this change does not add one.

## Evidence

- `GET /v1/host` returns the monitoring service's current host view. Nothing writes those readings into SQLite.
- `process_samples` stores process CPU and process memory. It does not store host CPU, host memory pressure, swap, thermal state, or cgroup limits.
- Retention already deletes process samples, events, and instances. There is no host series to purge or to measure.
- A diagnostic window can be up to 30 minutes. Pairing that window with the current host reading would label old process samples with a machine state from a different time.

Adding bounded host retention would be a new table in both the Go store and the Kotlin SQLDelight schema, plus retention and a footprint measurement. That stays deferred until a recorded query-cost measurement justifies it. No new collector is introduced here: the live host reading already exists.

## Contract

`GET /v1/host-correlation` aligns one process incarnation with the live host sample only.

The window must be positive and at most 30 minutes. The live sample counts as contemporaneous when it falls inside the window, the window is at most 2 minutes, the sample is at most 2 minutes old, and the requested PID and OS create time are in the live process snapshot.

| Result | Host payload |
|---|---|
| `aligned` | The live host sample, including its resource scope |
| `partial` | The live sample, labelled `live_point`, when the window is longer than 2 minutes but still contains that sample and the process |
| `stale` | Omitted. The sample is inside the window and older than 2 minutes |
| `unavailable` | Omitted. The window does not contain the live sample |
| `missing` | Omitted. No sample, a different host, or the process is not in the live snapshot |

`summed_process_rss_is_not_host_memory` is always set. Process RSS, proportional set size, physical footprint, and private bytes stay process metrics. Host memory and cgroup limits stay on the host sample and are not derived by adding process RSS.

Historical process evidence must not call `GET /v1/host` and treat that body as the host state for the old window. Use this endpoint, and treat a null host as no correlation.
