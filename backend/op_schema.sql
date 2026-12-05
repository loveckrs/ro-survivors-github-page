-- 如 ro_game 缺少 CREATE 權限，可由 MariaDB 管理員執行一次。
USE ro_survivors;

CREATE TABLE IF NOT EXISTS op_runs (account_id BIGINT UNSIGNED NOT NULL,run_key VARCHAR(128) NOT NULL,stage VARCHAR(128) NOT NULL,group_key VARCHAR(128) NULL,started_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,last_tick TIMESTAMP NULL,progress JSON NULL,finished TINYINT(1) NOT NULL DEFAULT 0,PRIMARY KEY(account_id,run_key),INDEX(group_key),FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_groups (group_key VARCHAR(128) PRIMARY KEY,created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,deadline DATETIME NOT NULL,result JSON NULL) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_group_members (group_key VARCHAR(128) NOT NULL,account_id BIGINT UNSIGNED NOT NULL,member_index INT NOT NULL,member_name VARCHAR(128) NOT NULL,done TINYINT(1) NOT NULL DEFAULT 0,claimed TINYINT(1) NOT NULL DEFAULT 0,picks JSON NOT NULL,PRIMARY KEY(group_key,account_id),UNIQUE KEY(group_key,member_index),FOREIGN KEY(group_key) REFERENCES op_groups(group_key) ON DELETE CASCADE,FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_claims (account_id BIGINT UNSIGNED NOT NULL,run_key VARCHAR(128) NOT NULL,granted JSON NOT NULL,PRIMARY KEY(account_id,run_key),FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_rare_rolls (
	account_id BIGINT UNSIGNED NOT NULL,
	run_key VARCHAR(128) NOT NULL,
	after_seconds SMALLINT UNSIGNED NOT NULL DEFAULT 840,
	rare TINYINT(1) NULL,
	PRIMARY KEY (account_id,run_key),
	FOREIGN KEY (account_id,run_key) REFERENCES op_runs(account_id,run_key) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_group_receipts (
	group_key VARCHAR(128) NOT NULL,
	account_id BIGINT UNSIGNED NOT NULL,
	run_key VARCHAR(128) NOT NULL,
	PRIMARY KEY (group_key,account_id),
	FOREIGN KEY (group_key,account_id) REFERENCES op_group_members(group_key,account_id) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_group_ballots (
	group_key VARCHAR(128) NOT NULL PRIMARY KEY,
	closes_at DATETIME NOT NULL,
	FOREIGN KEY (group_key) REFERENCES op_groups(group_key) ON DELETE CASCADE
) ENGINE=InnoDB;
