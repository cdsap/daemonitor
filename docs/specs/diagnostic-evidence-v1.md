# Diagnostic evidence v1

This contract implements the evidence foundation for issue #739 (D1a), based
on main `c5a804e45f50c8523f893d7c112deb6859d44705`. It defines sampling
semantics before new diagnostic rules and the diagnostics HTTP endpoint are
implemented. `analysis.PrepareMemoryEvidence` is rendering-neutral and does not
perform collection, persistence, or rule evaluation. Native CLI/TUI and Desktop
defaults and existing `/v1` responses stay unchanged.

## Current behavior and migration boundary

`analysis.Analyze` remains the legacy TUI RSS assessment. It filters by PID and
optional creation time, counts heap-bearing polling rows (including cached
repeats), and divides heap growth by the whole RSS window. The characterization
test records four heap rows containing two distinct acquisitions, with a
150-second RSS window and a 90-second heap window. It also lacks a host identity
argument and permits PID-only queries when creation time is zero. These semantics
must not be reused for the new endpoint. This is a source/fixture characterization,
not a claim of a reproduced production incident.

The existing RSS rule uses five samples, a two-minute minimum window, a
30-minute maximum window, a median of the first three values, 32 MiB noise,
256 MiB and 20% growth thresholds, 70% non-decreasing transitions, and a
1024 MiB high-growth threshold. Heap availability currently needs four rows.
Build retention bounds surrounding gaps at two minutes. D1a does not change
these rules or their TUI presentation. A later rule migration must version any
change in these definitions and replace the characterization deliberately.

## Identity, time and availability

Every query and observation carries the full identity `(host_id, pid,
create_time_ms)`, using `telemetry.ProcessIdentity`. Host ID must be nonblank,
PID positive, and creation time positive. PID-only queries and incomplete legacy
identities are errors; neither current host nor current incarnation may be guessed.
Mixed hosts or incarnations are rejected, including PID reuse with identical
observation timestamps. Evidence is own-process scope; descendant totals, host
pressure, heap and RSS are distinct signals.

All times are Unix milliseconds, with different meanings:

- `measured_at_ms`: successful acquisition completion for that metric. Heap
  comes from `heap_sampled_at_ms`, never the snapshot time. Unknown legacy
  acquisition time remains null. RSS adapters may use the native snapshot time
  only when that source guarantees a fresh OS acquisition.
- `observed_at_ms`: when the process snapshot carried the measurement, including
  a cached heap acquisition. It determines inclusion in the requested window.
- `ingested_at_ms`: actual receipt/persistence time if separately recorded;
  otherwise null. Existing storage timestamps must not be relabelled as ingestion
  time. Ingestion is not the rate denominator. When known it cannot precede
  observation in the same clock domain.

Values are nullable; missing, unsupported, failed or uncollected metrics never
become zero. Native `*_mb` memory values are integer MiB despite their legacy
names. Evidence labels them `MiB`, rates `MiB/h`, durations `ms`, counts as counts.
Heap availability must be respected by the source adapter, which supplies null
for an unavailable metric even if an old cached numeric field remains present.

## Sampling and coverage policy, schema 1

`PrepareMemoryEvidence` enforces these fixed thresholds independently of the
legacy rule constants. Changing the policy requires a versioned contract review.

| Property | Policy |
| --- | --- |
| Query window | Explicit closed `[since_ms, until_ms]`, positive endpoints, ordered, at most 30 minutes |
| Input bound | Explicit `limit`, 1–5000 observations; oversized input is an error, never silently truncated |
| RSS sufficiency | At least 5 distinct valid acquisitions |
| Heap sufficiency | At least 4 distinct valid acquisitions |
| Measurement span | At least 120000 ms from first to last valid acquisition, independently per metric |
| Maximum gap | At most 120000 ms, inclusive, between observations, between distinct acquisitions, and at both query edges |
| Invalid observations | Any invalid measurement makes that metric insufficient; the other metric remains independent |

Normalization sorts a copy by observation time. It excludes observations outside
the window, then validates acquisitions against creation time, query start and
observation time. Missing value or acquisition time increments `missing_count`.
Negative memory, conflicting values for one acquisition, a backwards acquisition
clock (including a return to an earlier cached acquisition), or inconsistent
known ingestion time increments `invalid_count`. Invalid identity rejects the
whole input rather than hiding a mixed series. Counters and gauges require
different reset handling: a heap/RSS decrease, including a measured zero after
GC, is valid gauge evidence. A cumulative counter decrease must end a counter
segment; this memory-only preparation does not calculate counter rates.

An identical acquisition timestamp and value increments `cached_count`, never
`measurement_count`. Equal values with different acquisition timestamps count
as distinct measurements. Acquisitions predating the query are invalid evidence
for this window; cached rows cannot extend its measurement span. Observation,
measurement, cached, missing and invalid counts are explicit. Measurement span
and maximum gap are reported, with stable limitation codes:
`too_few_measurements`, `short_measurement_window`, `observation_gap`, and
`invalid_measurements`. The query edges also detect a stale head or cached tail.

Sufficient series report first/last values, change and rate:
`(last_value - first_value) * 3600000 / (last_measured_at_ms - first_measured_at_ms)`.
This is endpoint evidence, not the legacy median-baseline growth heuristic.
Insufficient series retain counts and known timestamps but return null endpoint
values, change and rate. No percentage is invented for a zero baseline.

## Rule result and explanation contract

`analysis.Diagnostic` has an evidence `schema_version`, stable `rule_id`, positive
`rule_version`, complete identity, `scope`, explicit window, assessment, severity,
evidence, explanation, limitations and manual investigation hints. Evidence
carries its own schema and identity so it can be interpreted separately.

- `NO_DIAGNOSTIC`: the named rule was evaluated with sufficient required evidence
  and did not trigger. This does not establish that the process is healthy.
- `INSUFFICIENT_DATA`: required evidence was missing, stale, sparse, invalid or
  otherwise inadequate. Severity is `NONE`; limitations explain why.
- `DETECTED`: the rule triggered, with `INFO`, `WARNING` or `HIGH` severity as
  specified by that rule version. It is a signal, not a memory-leak verdict.

An empty result list means no rules were evaluated, not a healthy assessment.
Each evaluated rule returns a result even when it lacks evidence. A rule requiring
RSS only may evaluate with unavailable heap, while explicitly explaining that
limitation. `coverage.sufficient`, counts, gaps and limitations describe evidence
quality. There is no numeric confidence or calibrated diagnostic probability.

Explanations state what changed, units, scope and actual elapsed time. Use safe
static hints such as collecting a longer window, checking build activity and GC,
or manually taking a heap profile when appropriate. Do not automatically attach,
run probes, change JVM flags, or include command lines, paths, environment values,
raw tool output or secrets. Assessment/severity selection belongs to future rule
implementations, not the evidence preparer or renderer.

## Additive v1 HTTP convention (reserved, not enabled here)

The future local-IPC `GET /v1/diagnostics` endpoint uses required scalar query
parameters `schema_version=1`, `host_id`, `pid`, `create_time_ms`, `since_ms`,
`until_ms`, and `limit`. Their normalized form is `analysis.EvidenceQuery`.
Reject duplicate, malformed, unknown or out-of-range parameters with 400; no
implicit PID resolution, defaults, pagination across incarnations or clamping.
Unsupported schema versions return 400 with an explicit unsupported-version
error. Non-GET requests return 405. No complete matching history returns a
successful insufficient-data result per evaluated rule, not a fabricated zero
or an error that suggests another incarnation should be tried.

Negotiate through an optional additive `diagnostics` object on
`/v1/capabilities`: `schema_versions: [1]`, `max_window_ms: 1800000`,
`max_samples: 5000`, and `rules: [{id, version}]`. Publish this object only when
the endpoint and listed rules are actually available. Its absence means unsupported;
new clients must handle absence and 404 from older cores. Keep the existing
capabilities schema version and existing endpoint/field meanings unchanged.
Clients ignore unknown additive fields; incompatible semantics require a new
evidence schema or rule version. Query schema negotiation is independent of
core binary version and of the outer capabilities schema.

The response envelope is `{schema_version: 1, diagnostics: [...]}` using the
`Diagnostic` JSON shape. Array fields are always arrays, including empty arrays.
Metric absence is explicit JSON null. The server must fetch at most `limit + 1`
matching observations to detect overflow, then reject with 422
(`evidence_limit_exceeded`) when the input exceeds the requested bound. It must
not claim full coverage after a history query silently drops older rows. This
bound applies to the whole response's shared evidence input, not per rule.

## Storage and integration constraints

Use the existing bounded `process_samples`, acquisition timestamps and retention
policy. No migration or new persistence is justified for D1a. Go and Kotlin
shared SQLite schemas remain unchanged. Current `Store.History` joins
`process_instances` by host/PID/creation time but projects a `model.Process`
without host ID. A later endpoint implementation must preserve the stored host
identity through its query/projection before calling the evidence preparer; it
must not stamp all historical rows with `LocalHostID()`. Unknown host provenance
is a hard identity error until resolved by a source that can prove it.

Before enabling the endpoint/rules, revalidate dependencies #732 (elapsed-time,
reset and incarnation semantics) and #736 (architecture/upgrade compatibility)
after their implementations merge. Neither dependency was complete at this
baseline. D1a's independent in-memory contract does not assert that their runtime
or shared-database verification has passed. New persistence, counter diagnostics,
new collectors, UI changes and default changes require separate implementation.
