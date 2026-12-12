# Daemon history correlation

Daemon build history uses the Gradle `DefaultDaemonContext` UID as the daemon-lifetime
identity. The UID is preferred over the operating-system PID because a PID can be reused
after a daemon exits. If a new UID is observed for a PID while a build window is open, the
old window is closed as `INTERRUPTED` before events for the new lifetime are processed.

Rows created by older database versions, or rows whose log context did not contain a UID,
remain queryable by PID for compatibility. They are not treated as exact lifetime matches:
machine-readable build responses expose `daemonIdentityConfidence: "UNKNOWN"` and a null
`daemonIdentity`. Rows with a parsed UID expose `daemonIdentityConfidence: "EXACT"`.

PID searches therefore remain useful for historical data, but clients must inspect the
confidence field before combining rows. Daemon identities and confidence metadata do not
change the existing redaction boundary: command lines and log snippets are still redacted
before persistence and JSON exposure.

## Live recent builds and Desktop History

Under PreferGo (default Desktop / CLI), `daemonitor-cored` owns writes to the shared SQLite
`builds` table. Desktop **History** and Live daemon-scoped **recent builds** both read that
same retained-build persistence path:

- History: `HistoryService` → `BuildRepository.recent()` on the shared database.
- Live recent builds / CLI `builds --pid` / `GET /v1/builds`: cored queries the same table
  (Desktop uses `DaemonBuildSource` over the core socket).

When cored inserts a finished build, PreferGo polling fingerprints the shared table and sets
`buildsChanged`. Desktop then refreshes History and, if a Gradle daemon is selected, reloads
Live recent builds within one poll cycle—without leaving History or reselecting the process.

## Bazel phases and sampled RSS (headless API)

The retained outputs have different time and identity fields:

| Output | Fields useful for alignment |
| --- | --- |
| `GET /v1/builds?tool=BAZEL` | `build_id` (invocation ID), `daemon_pid`, build `start_time_ms` / `end_time_ms`, `bazel_profile`, `window_summaries` |
| `bazel_profile.phase_intervals` | `name`, absolute Unix `start_time_ms` / `end_time_ms` per trace phase |
| `window_summaries` | `host_id`, `pid`, process-incarnation `start_time_ms`, `process_type` and sampled window rollups |
| `GET /v1/processes/history` | `pid`, process-incarnation `start_time_ms`, `sampled_at_ms`, `rss_memory_mb` |
| `GET /v1/builds?tool=BAZEL&include_metrics=true&limit=20` | Optional retained BEP `bazel_details.metrics.timing` |

The audit found that `phase_seconds` and BEP analysis/execution durations alone
cannot place phase boundaries on an RSS timeline. Newly ingested trace profiles
therefore retain `phase_intervals` alongside the existing summaries; no database
migration or detail-query opt-in is needed. Older retained profiles may have only
`phase_seconds`; their boundaries are unknown. BEP-only builds still expose their
available metrics, but no phase intervals are fabricated from duration totals.

Trace timestamps are microseconds relative to the profile's own start timestamp
(`profile_start_ts`, falling back to the parsed profile date). Interval endpoints
are converted to Unix milliseconds, rounded down. They are independent of the
retained build start, which can change when BEP and profile rows merge. Complete
trace events keep their explicit bounds; instant phase markers extend to the next
marker, with the final marker extending to the trace end. A zero-length interval
is a point marker. Intervals are sorted by start time, retain repeated names and
combined Bazel phase labels, and use `[start_time_ms, end_time_ms)` for sample joins.
Do not split combined loading/analysis/execution labels into invented intervals.

### Supported query and join example

Query the same local core socket for both histories. Select a completed build by
invocation ID, then use its **BAZEL_SERVER** window summary to select an incarnation.
The build's `start_time_ms` is a build timestamp; the summary's `start_time_ms` is
the OS process creation timestamp. They are not interchangeable.

```bash
# Set SOCK to the core socket and BUILD_ID to a retained invocation ID.
curl --fail --silent --unix-socket "$SOCK" \
  'http://localhost/v1/builds?tool=BAZEL&limit=500' > builds.json
jq --arg id "$BUILD_ID" '.builds[] | select(.build_id == $id and .end_time_ms != null)' \
  builds.json > build.json
jq '.window_summaries[]? | select(.process_type == "BAZEL_SERVER")' build.json > server.json
```

Proceed with the sample query only when `server.json` contains one server reference
with a positive `start_time_ms`. Its `host_id` must match `/v1/health.host_id` from
this core: process history is local and does not expose a host selector. Do not
combine histories exported from different hosts or fall back to PID-only matching.
If the reference is absent, keep the phase intervals and report sample alignment
as unavailable.

```bash
curl --fail --silent --unix-socket "$SOCK" --get \
  --data-urlencode "pid=$(jq -r .pid server.json)" \
  --data-urlencode "start_time_ms=$(jq -r .start_time_ms server.json)" \
  --data-urlencode "since_ms=$(jq -r .start_time_ms build.json)" \
  --data-urlencode 'type=BAZEL_SERVER' --data-urlencode 'limit=5000' \
  'http://localhost/v1/processes/history' > samples.json

jq -n --slurpfile b build.json --slurpfile r server.json --slurpfile h samples.json '
  $b[0] as $build | $r[0] as $server |
  {build_id: $build.build_id,
   phases: [($build.bazel_profile.phase_intervals // [])[] | . as $phase |
     {phase: $phase, samples: [ $h[0].processes[] |
       select(.pid == $server.pid and .start_time_ms == $server.start_time_ms) |
       select(.sampled_at_ms >= $build.start_time_ms and .sampled_at_ms <= $build.end_time_ms) |
       select(.sampled_at_ms >= $phase.start_time_ms and .sampled_at_ms < $phase.end_time_ms) |
       {sampled_at_ms, rss_memory_mb} ]} ]}'
```

Build queries return at most 500 rows (20 with `include_metrics=true`). Process
history returns the most recent matching samples, ascending, at most 5000 rows;
it has no end-bound or pagination parameter. Filter the end locally as above.
A limit-sized response may omit earlier observations, so it does not prove full
coverage. Retention and sub-poll builds can also leave no samples in an interval.

Missing phase metadata and missing RSS remain separate: absent `bazel_profile` or
`phase_intervals` means phase timing is unavailable; a known interval with an
empty sample list means no retained samples matched it. Missing window summaries
and omitted peak/average RSS are not zero memory. RSS without phases remains
usable as process history. Server-only RSS needs no worker samples or JVM heap
probe to align with phases. `rss_memory_mb` is the server's sampled OS RSS;
aggregate build peaks can include owned descendants or a subtree total and must
not be substituted for individual server samples.

Different output bases can build concurrently: join by invocation and server
incarnation, never by time overlap or project path alone. Sequential invocations
on a warm server share the same incarnation but have separate phase intervals.
Phase/sample overlap supplies timing context; it does not establish which action
allocated memory or make retained warm-server memory attributable to one build.
