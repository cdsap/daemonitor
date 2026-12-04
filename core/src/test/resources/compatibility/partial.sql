-- App-aligned samples only: all other shared tables are absent.
CREATE TABLE process_samples (
 id INTEGER PRIMARY KEY AUTOINCREMENT, timestamp INTEGER NOT NULL,
 pid INTEGER NOT NULL, parent_pid INTEGER NOT NULL, process_type TEXT NOT NULL,
 command_line TEXT NOT NULL, working_directory TEXT, project_path TEXT, max_heap_mb INTEGER, rss_memory_mb INTEGER NOT NULL, cpu_percent REAL,
 status TEXT NOT NULL, start_time_ms INTEGER NOT NULL DEFAULT 0);
INSERT INTO process_samples(timestamp,pid,parent_pid,process_type,command_line,rss_memory_mb,cpu_percent,status,start_time_ms)
VALUES(2000,42,1,'GRADLE_DAEMON','java -Dtoken=*** GradleDaemon',128,0.0,'R',1000),
(2000,42,1,'GRADLE_DAEMON','java -Dtoken=*** GradleDaemon',64,NULL,'R',3000);
