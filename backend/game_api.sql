USE ro_survivors;
CREATE TABLE IF NOT EXISTS character_presets (
 account_id BIGINT UNSIGNED NOT NULL,
 char_id VARCHAR(128) NOT NULL,
 slot_id VARCHAR(32) NOT NULL,
 data JSON NOT NULL,
 label VARCHAR(64) NULL,
 PRIMARY KEY(account_id,char_id,slot_id),
 FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS game_runs (
 account_id BIGINT UNSIGNED NOT NULL,
 run_key VARCHAR(128) NOT NULL,
 stage VARCHAR(128) NOT NULL,
 char_id VARCHAR(128) NOT NULL,
 started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(account_id,run_key),
 FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;
