-- Captured through v1.4.0-identical WatcherDatabase.open/save. See README.md.
BEGIN TRANSACTION;
CREATE TABLE bazel_build_details (
    build_id         TEXT PRIMARY KEY NOT NULL REFERENCES builds(build_id) ON DELETE CASCADE,
    schema_version   INTEGER NOT NULL CHECK (schema_version = 1),
    bazel_version    TEXT,
    source_format    TEXT NOT NULL CHECK (source_format IN ('json', 'binary')),
    collection_state TEXT NOT NULL CHECK (collection_state IN ('partial', 'sealed', 'truncated', 'invalid')),
    updated_at_ms    INTEGER NOT NULL,
    metrics_json     TEXT NOT NULL CHECK (length(CAST(metrics_json AS BLOB)) <= 1048576)
);
CREATE TABLE builds (
    build_id         TEXT PRIMARY KEY,
    daemon_pid       INTEGER NOT NULL,
    daemon_identity  TEXT,
    command_line     TEXT,                
    working_directory TEXT,
    project_path     TEXT,
    start_time       INTEGER NOT NULL,
    end_time         INTEGER,
    duration_seconds REAL,
    peak_memory_mb   INTEGER,
    avg_memory_mb    INTEGER,
    peak_cpu_percent REAL,
    inferred_source  TEXT NOT NULL DEFAULT 'UNKNOWN',
    final_status     TEXT NOT NULL,
    log_snippet      TEXT,                
    agent            TEXT,                
    agent_provider   TEXT,                
    tool             TEXT NOT NULL DEFAULT 'GRADLE', 
    bazel_profile    TEXT,                
    window_summaries TEXT                 
);
INSERT INTO "builds" VALUES('upgrade-build',42,NULL,NULL,NULL,NULL,1000,NULL,NULL,NULL,NULL,NULL,'IDE','SUCCESS','-Ppassword=***',NULL,NULL,'GRADLE',NULL,NULL);
CREATE TABLE collection_capabilities (
    capability_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    source TEXT NOT NULL,
    supported INTEGER NOT NULL,
    available INTEGER NOT NULL,
    details_json TEXT,
    updated_at INTEGER NOT NULL
);
CREATE TABLE metric_definitions (
    metric_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    unit TEXT,
    kind TEXT NOT NULL,
    temporality TEXT NOT NULL,
    source TEXT NOT NULL,
    platform TEXT,
    UNIQUE(name, source, platform)
);
CREATE TABLE metric_samples (
    sample_id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp INTEGER NOT NULL,
    instance_id TEXT NOT NULL REFERENCES process_instances(id),
    scope_id TEXT REFERENCES resource_scopes(scope_id),
    metric_id TEXT NOT NULL REFERENCES metric_definitions(metric_id),
    int_value INTEGER,
    real_value REAL,
    source TEXT NOT NULL,
    sampled_at INTEGER NOT NULL,
    CHECK ((int_value IS NOT NULL AND real_value IS NULL) OR
           (int_value IS NULL AND real_value IS NOT NULL))
);
CREATE TABLE observation_session_process_summaries (
    session_name TEXT NOT NULL,
    host_id TEXT NOT NULL,
    pid INTEGER NOT NULL,
    start_time_ms INTEGER NOT NULL,
    process_type TEXT NOT NULL DEFAULT '',
    sample_count INTEGER NOT NULL,
    first_rss_mb INTEGER NOT NULL,
    peak_rss_mb INTEGER NOT NULL,
    last_rss_mb INTEGER NOT NULL,
    delta_rss_mb INTEGER NOT NULL,
    association TEXT NOT NULL,
    PRIMARY KEY(session_name, host_id, pid, start_time_ms),
    FOREIGN KEY(session_name) REFERENCES observation_sessions(name)
);
CREATE TABLE observation_session_processes (
    session_name TEXT NOT NULL,
    host_id TEXT NOT NULL,
    pid INTEGER NOT NULL,
    start_time_ms INTEGER NOT NULL,
    process_type TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(session_name, host_id, pid, start_time_ms),
    FOREIGN KEY(session_name) REFERENCES observation_sessions(name)
);
CREATE TABLE observation_sessions (
    name TEXT PRIMARY KEY NOT NULL,
    host_id TEXT NOT NULL,
    association TEXT NOT NULL,
    opened_at_ms INTEGER NOT NULL,
    closed_at_ms INTEGER,
    response_json TEXT
);
CREATE TABLE process_command_lines (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    command_line TEXT NOT NULL UNIQUE
);
INSERT INTO "process_command_lines" VALUES(1,'java -Dtoken=*** GradleDaemon');
CREATE TABLE process_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    schema_version INTEGER NOT NULL DEFAULT 1,
    event_type TEXT NOT NULL,
    timestamp_ms INTEGER NOT NULL,
    process_instance_id TEXT NOT NULL,
    pid INTEGER NOT NULL,
    process_type TEXT,
    source TEXT NOT NULL DEFAULT 'process_poll',
    metadata_json TEXT
);
CREATE TABLE process_instances (
    id TEXT PRIMARY KEY NOT NULL,
    host_id TEXT NOT NULL DEFAULT '',
    pid INTEGER NOT NULL,
    create_time_ms INTEGER NOT NULL,
    process_type TEXT NOT NULL,
    name TEXT,
    command_line TEXT NOT NULL DEFAULT '',
    first_observed_ms INTEGER NOT NULL,
    last_observed_ms INTEGER NOT NULL,
    disappeared_at_ms INTEGER,
    UNIQUE(host_id, pid, create_time_ms)
);
INSERT INTO "process_instances" VALUES('42:1000','',42,1000,'GRADLE_DAEMON',NULL,'',1000,2000,NULL);
INSERT INTO "process_instances" VALUES('42:3000','',42,3000,'GRADLE_DAEMON',NULL,'',3000,2000,NULL);
CREATE TABLE process_samples (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp         INTEGER NOT NULL,
    pid               INTEGER NOT NULL,
    parent_pid        INTEGER NOT NULL,
    process_type      TEXT NOT NULL,
    command_line_id   INTEGER,
    command_line      TEXT NOT NULL,      
    working_directory TEXT,
    project_path      TEXT,
    cpu_percent       REAL,
    rss_memory_mb     INTEGER NOT NULL,
    max_heap_mb       INTEGER,           
    heap_used_mb      INTEGER,           
    heap_committed_mb INTEGER,           
    heap_max_mb       INTEGER,           
    heap_sampled_at_ms INTEGER,          
    heap_available    INTEGER,           
    virtual_memory_mb INTEGER,
    swap_memory_mb INTEGER,
    thread_count INTEGER,
    read_bytes INTEGER,
    write_bytes INTEGER,
    read_operations INTEGER,
    write_operations INTEGER,
    minor_page_faults INTEGER,
    major_page_faults INTEGER,
    voluntary_context_switches INTEGER,
    involuntary_context_switches INTEGER,
    open_file_descriptors INTEGER,
    metaspace_used_mb INTEGER,
    metaspace_committed_mb INTEGER,
    young_gc_count INTEGER,
    young_gc_time_ms INTEGER,
    old_gc_count INTEGER,
    old_gc_time_ms INTEGER,
    java_version TEXT,
    java_vendor TEXT,
    active_processor_count INTEGER,
    jit_present INTEGER,
    jit_compiled_count INTEGER,
    jit_failed_count INTEGER,
    jit_invalid_count INTEGER,
    jit_compilation_time_seconds REAL,
    classes_present INTEGER,
    classes_loaded INTEGER,
    classes_unloaded_total INTEGER,
    classes_loaded_total INTEGER,
    classes_time_seconds REAL,
    young_gc_time_seconds REAL,
    full_gc_time_seconds REAL,
    concurrent_gc_time_seconds REAL,
    total_gc_time_seconds REAL,
    start_time_ms INTEGER NOT NULL DEFAULT 0,
    status            TEXT NOT NULL
);
INSERT INTO "process_samples" VALUES(1,2000,42,1,'GRADLE_DAEMON',1,'',NULL,NULL,0.0,128,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,1000,'R');
INSERT INTO "process_samples" VALUES(2,2000,42,1,'GRADLE_DAEMON',1,'',NULL,NULL,NULL,64,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,3000,'R');
CREATE TABLE resource_scopes (
    scope_id TEXT PRIMARY KEY,
    scope_type TEXT NOT NULL,
    identity TEXT NOT NULL,
    metadata_json TEXT,
    first_observed_at INTEGER NOT NULL,
    last_observed_at INTEGER NOT NULL,
    UNIQUE(scope_type, identity)
);
CREATE INDEX process_samples_pid_ts ON process_samples(pid, timestamp);
CREATE INDEX process_samples_ts ON process_samples(timestamp);
CREATE INDEX process_samples_command_line ON process_samples(command_line_id);
CREATE INDEX builds_start ON builds(start_time);
CREATE INDEX builds_project ON builds(project_path);
CREATE INDEX builds_tool ON builds(tool);
CREATE INDEX process_instances_pid ON process_instances(pid);
CREATE INDEX process_instances_last_obs ON process_instances(last_observed_ms);
CREATE INDEX process_instances_alive ON process_instances(disappeared_at_ms);
CREATE INDEX metric_samples_instance_metric_ts ON metric_samples(instance_id, metric_id, timestamp);
CREATE INDEX metric_samples_metric_ts ON metric_samples(metric_id, timestamp);
CREATE INDEX process_events_ts ON process_events(timestamp_ms);
CREATE INDEX process_events_instance_ts ON process_events(process_instance_id, timestamp_ms);
CREATE INDEX observation_sessions_opened ON observation_sessions(opened_at_ms);
DELETE FROM "sqlite_sequence";
INSERT INTO "sqlite_sequence" VALUES('process_command_lines',2);
INSERT INTO "sqlite_sequence" VALUES('process_samples',2);
COMMIT;
