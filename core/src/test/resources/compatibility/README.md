# Shared compatibility fixtures

Both `SharedSchemaMigrationTest` (Kotlin) and `TestSharedUpgradeFixtures` (Go)
load these SQL dumps into fresh temporary databases. Keep them frozen when the
current schema changes: regenerating from the new schema would erase upgrade
coverage. SQL dumps keep the fixture reviewable without committing SQLite/WAL
files. They contain synthetic, already redacted data only.

## Provenance

`v1.4.0` is annotated tag object `32c25eaff3c6d2d03ce128bd343d784ab4fd1db5`,
pointing to commit `c5a804e45f50c8523f893d7c112deb6859d44705`.

- `go-1.4.0.sql`: captured from an actual SQLite database created by compiling
  the tagged `cored` source in isolation. The capture called `store.Open`,
  `InsertSnapshotForHost("upgrade-host", ...)`, `InsertBuild`, and `Close`.
  It includes Go's lifecycle table definitions, normalized command dictionary,
  indexes and schema version 18. `InsertSnapshotForHost` writes samples; the
  coordinator's lifecycle events are covered by the existing lifecycle tests.
- `kotlin-1.4.0.sql`: captured from a fresh database using
  `WatcherDatabase.open`, two `save(GradleProcess, timestamp)` calls, one
  `save(Build)` and `close`. The Kotlin store and SQLDelight schema are identical
  at the tag and the reviewed baseline (the store blob is
  `b4b3425231091788779faec30f6cafd257c7c796`). This is Kotlin writer output,
  including its process-instance rows, rather than hand-written Go-shaped SQL.
- `partial.sql`: app-aligned base process samples, without any other tables.
- `legacy.sql`: inline command-line samples without the optional metric columns
  and a historical Kotlin-shaped builds table. The older Go `timestamp_ms`
  conversion remains covered separately by `TestMigratesLegacyProcessSamplesTimestamp`.

The captures used PID 42, parent PID 1, start times 1000 and 3000, sample time
2000, RSS 128 and 64 MB, and CPU 0.0 and unavailable respectively. Both commands
are `java -Dtoken=*** GradleDaemon`; heap/JIT/class metrics are unavailable.
The retained build is `upgrade-build`, starts at 1000, has source IDE, status
SUCCESS and snippet `-Ppassword=***`. These small synthetic timestamps distinguish
identity fields from observation time; they are not a live process trace.

Capture a database only after closing its writer, then export with Python
`sqlite3.Connection.iterdump()`. Append the original `PRAGMA user_version` for
Go (iterdump omits it). Strip SQL schema comments from Kotlin dumps, since the
test loader deliberately accepts only semicolon-separated statements without
triggers or semicolons inside literals/comments. Never use a user's database.

Both consumers open each shape twice, append a new incarnation between opens,
and verify old samples/builds, redaction, measured zero versus unavailable,
normalized versus inline commands, and process start identities survive.

## Shared policies

`policies.tsv` is consumed by `SharedPolicyFixturesTest` and
`TestSharedPolicyFixtures`. Each non-comment line has four tab-separated fields:
policy, input, ancestry (comma separated for source attribution), expected value.
It covers shared role classification, command redaction, and source attribution
precedence. Platform-specific native classification, ancestor ownership and
metric availability retain their richer existing test suites. Desktop Attach
and native JVM probes intentionally have different acquisition mechanisms; these
fixtures do not require their measurement availability to match.
