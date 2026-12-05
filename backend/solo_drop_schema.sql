CREATE TABLE IF NOT EXISTS op_solo_drop_runs (
 account_id BIGINT UNSIGNED NOT NULL,
 run_key VARCHAR(128) NOT NULL,
 seed INT UNSIGNED NOT NULL,
 mult DOUBLE NOT NULL,
 speed TINYINT UNSIGNED NOT NULL,
 easy TINYINT(1) NOT NULL,
 PRIMARY KEY(account_id,run_key),
 FOREIGN KEY(account_id,run_key) REFERENCES op_runs(account_id,run_key) ON DELETE CASCADE
) ENGINE=InnoDB;
