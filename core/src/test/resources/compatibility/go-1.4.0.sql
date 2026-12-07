-- Created by v1.4.0 store.Open + InsertSnapshotForHost + InsertBuild. See README.md.
BEGIN TRANSACTION;
CREATE TABLE bazel_build_details (
  build_id TEXT PRIMARY KEY NOT NULL REFERENCES builds(build_id) ON DELETE CASCADE,
  schema_version INTEGER NOT NULL CHECK (schema_version = 1),
  bazel_version TEXT,
  source_format TEXT NOT NULL CHECK (source_format IN ('json', 'binary')),
  collection_state TEXT NOT NULL CHECK (collection_state IN ('partial', 'sealed', 'truncated', 'invalid')),
  updated_at_ms INTEGER NOT NULL,
  metrics_json TEXT NOT NULL CHECK (length(CAST(metrics_json AS BLOB)) <= 1048576)
);
CREATE TABLE build_observation_sessions (
  session_id TEXT PRIMARY KEY NOT NULL,
  ecosystem TEXT NOT NULL DEFAULT '',
  mode TEXT NOT NULL DEFAULT 'explicit',
  root_project_path TEXT NOT NULL DEFAULT '',
  command_line TEXT,
  build_id TEXT,
  ci_job_id TEXT,
  host_id TEXT NOT NULL DEFAULT '',
  anchor_pid INTEGER NOT NULL DEFAULT 0,
  anchor_start_time_ms INTEGER NOT NULL DEFAULT 0,
  started_at_ms INTEGER NOT NULL,
  ended_at_ms INTEGER,
  outcome TEXT NOT NULL DEFAULT '',
  concurrent_overlap INTEGER NOT NULL DEFAULT 0,
  total_peak_rss_mb INTEGER NOT NULL DEFAULT 0,
  total_peak_footprint_bytes INTEGER,
  total_cpu_seconds REAL,
  max_parallelism INTEGER NOT NULL DEFAULT 0,
  summary_json TEXT
);
CREATE TABLE build_session_process_links (
  session_id TEXT NOT NULL,
  pid INTEGER NOT NULL,
  start_time_ms INTEGER NOT NULL DEFAULT 0,
  process_type TEXT NOT NULL,
  name TEXT,
  association TEXT NOT NULL,
  first_rss_mb INTEGER,
  peak_rss_mb INTEGER,
  last_rss_mb INTEGER,
  peak_footprint_bytes INTEGER,
  cpu_seconds REAL,
  disk_read_bytes INTEGER,
  disk_write_bytes INTEGER,
  sample_count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (session_id, pid, start_time_ms)
);
CREATE TABLE builds (
  build_id TEXT PRIMARY KEY,
  daemon_pid INTEGER NOT NULL,
  daemon_identity TEXT,
  command_line TEXT,
  working_directory TEXT,
  project_path TEXT,
  start_time INTEGER NOT NULL,
  end_time INTEGER,
  duration_seconds REAL,
  peak_memory_mb INTEGER,
  avg_memory_mb INTEGER,
  peak_cpu_percent REAL,
  inferred_source TEXT NOT NULL DEFAULT 'UNKNOWN',
  final_status TEXT NOT NULL,
  log_snippet TEXT,
  agent TEXT,
  agent_provider TEXT,
  tool TEXT NOT NULL DEFAULT 'GRADLE',
  bazel_profile TEXT,
  window_summaries TEXT
);
INSERT INTO "builds" VALUES('upgrade-build',42,NULL,NULL,NULL,NULL,1000,NULL,NULL,NULL,NULL,NULL,'IDE','SUCCESS','-Ppassword=***',NULL,NULL,'GRADLE',NULL,NULL);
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
  disappeared_at_ms INTEGER, jvm_flags_json TEXT,
  UNIQUE(host_id, pid, create_time_ms)
);
CREATE TABLE process_samples (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  command_line_id INTEGER,
  timestamp INTEGER NOT NULL,
  host_id TEXT NOT NULL DEFAULT '',
  pid INTEGER NOT NULL,
  parent_pid INTEGER NOT NULL DEFAULT 0,
  owner_pid INTEGER,
  owner_start_time_ms INTEGER,
  process_type TEXT NOT NULL,
  build_system TEXT,
  runtime TEXT,
  toolchain TEXT,
  command_line TEXT NOT NULL,
  working_directory TEXT,
  project_path TEXT,
  cpu_percent REAL,
	cpu_user_seconds_total REAL,
	cpu_system_seconds_total REAL,
	cpu_total_seconds_total REAL,
	cpu_cores_used REAL,
	logical_processor_count INTEGER,
  rss_memory_mb INTEGER NOT NULL,
  subtree_rss_memory_mb INTEGER,
  subtree_cpu_percent REAL,
	virtual_memory_mb INTEGER,
	swap_memory_mb INTEGER,
	resident_bytes INTEGER,
	virtual_bytes INTEGER,
	private_committed_bytes INTEGER,
	proportional_bytes INTEGER,
	physical_footprint_bytes INTEGER,
	swap_bytes INTEGER,
	peak_resident_bytes INTEGER,
	proportional_sampled_at_ms INTEGER,
	thread_count INTEGER,
	read_bytes INTEGER,
	write_bytes INTEGER,
	disk_read_bytes INTEGER,
	disk_write_bytes INTEGER,
	read_operations INTEGER,
	write_operations INTEGER,
	minor_page_faults INTEGER,
	major_page_faults INTEGER,
	voluntary_context_switches INTEGER,
	involuntary_context_switches INTEGER,
	open_file_descriptors INTEGER,
  max_heap_mb INTEGER,
  heap_used_mb INTEGER,
  heap_committed_mb INTEGER,
  heap_max_mb INTEGER,
  heap_sampled_at_ms INTEGER,
  jvm_sampled_at_ms TEXT,
  heap_available INTEGER,
  status TEXT NOT NULL,
  name TEXT,
  min_heap_mb INTEGER,
  gc TEXT,
	metaspace_used_mb INTEGER,
	metaspace_committed_mb INTEGER,
	young_gc_count INTEGER,
	young_gc_time_ms INTEGER,
	old_gc_count INTEGER,
	old_gc_time_ms INTEGER,
	full_gc_count INTEGER,
	concurrent_gc_count INTEGER,
	total_gc_count INTEGER,
	java_version TEXT,
	java_runtime_version TEXT,
	java_vendor TEXT,
	java_vm_name TEXT,
	java_vm_version TEXT,
	os_name TEXT,
	os_arch TEXT,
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
  automated INTEGER NOT NULL DEFAULT 0
);
INSERT INTO "process_samples" VALUES(1,1,2000,'upgrade-host',42,1,NULL,NULL,'GRADLE_DAEMON','GRADLE','JVM','UNKNOWN','',NULL,NULL,0.0,NULL,NULL,NULL,NULL,NULL,128,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,'null',0,'R','java',NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,0,NULL,NULL,NULL,NULL,0,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,1000,0);
INSERT INTO "process_samples" VALUES(2,1,2000,'upgrade-host',42,1,NULL,NULL,'GRADLE_DAEMON','GRADLE','JVM','UNKNOWN','',NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,64,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,'null',0,'R','java',NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,0,NULL,NULL,NULL,NULL,0,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,3000,0);
CREATE INDEX process_samples_ts ON process_samples(timestamp);
CREATE INDEX process_samples_pid_ts ON process_samples(pid, timestamp);
CREATE INDEX process_samples_command_line ON process_samples(command_line_id);
CREATE INDEX builds_start ON builds(start_time);
CREATE INDEX builds_project ON builds(project_path);
CREATE INDEX builds_daemon_pid ON builds(daemon_pid);
CREATE INDEX builds_tool ON builds(tool);
CREATE INDEX process_instances_last_obs ON process_instances(last_observed_ms);
CREATE INDEX process_instances_alive ON process_instances(disappeared_at_ms);
CREATE INDEX process_events_ts ON process_events(timestamp_ms);
CREATE INDEX process_events_instance_ts ON process_events(process_instance_id, timestamp_ms);
CREATE INDEX build_observation_sessions_started ON build_observation_sessions(started_at_ms);
CREATE INDEX build_observation_sessions_ecosystem ON build_observation_sessions(ecosystem, started_at_ms);
CREATE INDEX build_session_process_links_session ON build_session_process_links(session_id);
DELETE FROM "sqlite_sequence";
INSERT INTO "sqlite_sequence" VALUES('process_command_lines',2);
INSERT INTO "sqlite_sequence" VALUES('process_samples',2);
COMMIT;
PRAGMA user_version = 18;
