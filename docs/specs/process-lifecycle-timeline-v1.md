# Process lifecycle timeline v1

`GET /v1/processes/timeline` projects existing `process_instances`,
`process_events`, and persisted build session links. This is a process timeline,
not a Gradle task timeline. No collector, metric, persistence format, writer
ownership or default entrypoint changes. Database version remains 18; two
additive indexes support host and incarnation lookups in both existing and new
SQLite databases.

## Query and bounds

Required scalar parameters: `schema_version=1`, `host_id`, `since_ms`, `until_ms`,
`limit`. Optional scalars: `instance_id`, `session_id`, `role`, `ecosystem`.
Unknown, duplicate, empty, malformed and invalid parameters return 400;
unsupported versions return 400; methods other than GET return 405.

Times are Unix milliseconds. The explicit closed window must be positive,
ordered and no longer than seven days. Unlike diagnostic measurement windows,
lifecycle windows can span days. `limit` is 1–5000 **total records**: lanes plus
all their matching events and relationships. Every read uses `remaining + 1`
to detect overflow. Overflow returns 422 `timeline_limit_exceeded`, with no
partial response; narrow filters/window or increase the limit. The API cancels
query work after five seconds and honors request cancellation. Reads share one
SQLite transaction so concurrent polls cannot split a projection across states.

`/v1/capabilities.timeline` advertises `schema_versions: [1]`,
`max_window_ms: 604800000`, `max_records: 5000`. Absence or endpoint 404 from an
older core means unsupported. Existing capabilities and events fields keep
their meanings. The diagnostic endpoint remains independent.

One request selects exactly one explicit host. An optional incarnation ID is an
exact match, never a PID lookup. Host/PID/OS creation time form each lane key.
A session filter selects matching lanes but retains **all** overlapping persisted
relationships on those lanes, including concurrent ambiguous associations.
Joining links requires matching session host, PID and OS creation time. Legacy
unknown creation times or host IDs are never stamped with the current identity.

Role is the latest persisted `process_type`, matched exactly. Ecosystem filtering
uses the existing conservative role classification (`gradle`, `bazel`, `xcode`,
`amper`, `unknown`); unattributed Kotlin daemons remain `UNKNOWN`. Relationship
ecosystems are separate persisted session evidence and do not override lane
classification. Session relationships overlap the requested window. In-progress
session links may be absent until session finalization; absence does not prove
no relationship. Confirmed, inferred and ambiguous associations retain their
stored meaning; concurrent sessions are never resolved by picking a winner.

## Evidence and uncertainty

The response is `{schema_version: 1, query: {...}, lanes: [...], limitations: [...]}`.
Arrays are always arrays, even for empty results. Lanes are ordered by first
observation and incarnation ID; events by timestamp and durable event ID;
relationships by session ID. Event schema, type, source, timestamp and incarnation
are retained. No command lines, project paths, environment, JVM flag values,
session names or raw tool output are selected or exported.

Each lane has OS `create_time_ms`, `first_observed_ms`, `last_observed_ms`, nullable
`disappearance_detected_ms`, and latest persisted `state` (`active` or
`disappeared`). First observation is not creation. Last observation is not exit.
Disappearance means a later poll did not see the process, not an exact exit time.
An active record is not proof the process is still alive now. State and endpoint
timestamps are latest retained evidence, not reconstructed state at `until_ms`.

Lanes must have been first observed by the window end and either have last
observation/disappearance at or after its start, or have no recorded disappearance.
Endpoints may therefore lie outside the window. Events are restricted to the
window. Empty/stale intervals remain unknown. Lifecycle retention may remove
old events; endpoints are not a claim of continuous observation or complete
history. A returning incarnation keeps its identity and original first observation;
retained disappearance events remain visible. Processes missed between polls
are never reconstructed. The API contains no exact exit field or exit status.

## Clients

- Native CLI: `daemonitor-cli timeline --since 30m --format json --limit 5000`.
  Optional `--host-id`, `--instance-id`, `--session-id`, `--role`, `--ecosystem`
  apply on the server, before bounding. Default window is 15m and default record
  limit is 500. `--pid` is rejected: select an exact incarnation instead.
  Plain output includes events and session associations. JSON preserves the
  envelope; each JSONL record carries its query and limitations. CSV includes
  observation/detection times, identity, associations, events, window and limitations.
- Native TUI: `t` opens the connected host's last 30 minutes, including disappeared
  lanes; `j/k` scroll, `r` refresh, `esc` returns. Unsupported/oversized queries show
  an explicit error. `top --since 1h --host-id HOST --role GRADLE_DAEMON`
  configures the timeline; incarnation, session, ecosystem and limit flags also
  apply. Existing process monitor defaults remain unchanged.
- Desktop: Process visualizer → Process lifecycles. Host, role, ecosystem,
  incarnation, session and window filters call the same HTTP contract through
  the identity-bound core adapter, for shared storage and forwarded connections.
  Dots mark first/last observation inside the window; event ticks mark lifecycle
  events. Dotted spans are unknown intervals, never continuous task/execution bars.
  Text preserves endpoint and disappearance evidence, including outside-window
  endpoints and every association. Busy lanes page events/relationships in groups
  of 20 to bound composition work. New requests/connection invalidation discard
  stale results. JVM-only collection reports unsupported instead of deriving a
  different timeline from local samples.

## Reproducible acceptance checks

Run from `cored`:

```sh
go test ./internal/store ./internal/api ./internal/command ./internal/tui ./internal/client -run 'TestTimeline|TestObservationsDoNotDisappearOtherHosts|TestProcessInstances|TestResurrection|TestDisappearance|TestConfigurationObserved|TestSchemaVersionIncludes' -count=1
```

Run from the repository root:

```sh
./gradlew :core-ipc:test --tests '*GoCoreTimelineTest' --tests '*GoCoreProcessSourceTest' --tests '*BoundGoCoreIpcTest' :test --tests '*ProcessLifecycle*' --tests '*WatcherServiceTest' --tests '*VisualTimelineViewModelTest'
```

- Store tests cover PID reuse, host isolation (including host-scoped disappearance),
  observation vs creation/detection, no reconstruction for unseen processes,
  incarnation/role/ecosystem/session filters and retained ambiguity.
- The large-history test inserts 20,000 old incarnations, bounds a filtered query
  with a one-second deadline, checks cancellation, and verifies event overflow
  returns an error rather than truncated history.
- API tests cover validation, methods, schema versions, record overflow, privacy,
  and real store→HTTP→native-client projection on local/forwarded transports.
- `fixtures/process-timeline-v1.json` is checked against that actual API result
  and parsed by the Desktop adapter tests: both clients retain the same host,
  reused PID incarnations, timestamps and ambiguous session relationships.
- Compose and view model tests render lane evidence and filters, check observation
  marker clipping, preserve ambiguity, and discard stale connection/query results.
  Native output tests cover JSON/JSONL/plain/CSV and the compact TUI projection.
