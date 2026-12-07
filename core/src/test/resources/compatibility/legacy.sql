-- Old inline command lines and optional metric columns absent.
CREATE TABLE process_samples (
 id INTEGER PRIMARY KEY AUTOINCREMENT, timestamp INTEGER NOT NULL,
 pid INTEGER NOT NULL, parent_pid INTEGER NOT NULL, process_type TEXT NOT NULL,
 command_line TEXT NOT NULL, working_directory TEXT, project_path TEXT, max_heap_mb INTEGER, rss_memory_mb INTEGER NOT NULL, cpu_percent REAL,
 status TEXT NOT NULL, start_time_ms INTEGER NOT NULL DEFAULT 0);
INSERT INTO process_samples(timestamp,pid,parent_pid,process_type,command_line,rss_memory_mb,cpu_percent,status,start_time_ms)
VALUES(2000,42,1,'GRADLE_DAEMON','java -Dtoken=*** GradleDaemon',128,0.0,'R',1000),
(2000,42,1,'GRADLE_DAEMON','java -Dtoken=*** GradleDaemon',64,NULL,'R',3000);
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
INSERT INTO builds(build_id,daemon_pid,start_time,inferred_source,final_status,log_snippet) VALUES('upgrade-build',42,1000,'IDE','SUCCESS','-Ppassword=***');
