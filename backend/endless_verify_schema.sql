CREATE TABLE IF NOT EXISTS endless_rank_jobs (
 run_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
 account_id BIGINT UNSIGNED NOT NULL,
 char_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 state ENUM('queued','working','verified','rejected','failed') NOT NULL DEFAULT 'queued',
 attempts TINYINT UNSIGNED NOT NULL DEFAULT 0,
 lease BIGINT UNSIGNED NOT NULL DEFAULT 0,
 available_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP()),
 payload JSON NULL,
 verdict VARCHAR(32) NOT NULL DEFAULT '',
 created_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP()),
 INDEX endless_rank_next (state, available_at),
 INDEX endless_rank_owner (account_id,char_id,state),
 FOREIGN KEY (run_id) REFERENCES endless_local_runs(id) ON DELETE CASCADE
) ENGINE=InnoDB;
