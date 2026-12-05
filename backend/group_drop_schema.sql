-- Apply to the selected game schema after op_schema.sql if the game user cannot create tables.
CREATE TABLE IF NOT EXISTS op_group_drop_runs (
	group_key VARCHAR(128) NOT NULL PRIMARY KEY,
	stage VARCHAR(128) NOT NULL,
	seed INT UNSIGNED NOT NULL,
	mult DOUBLE NOT NULL,
	easy BOOLEAN NOT NULL,
	terminal_account BIGINT UNSIGNED NULL,
	terminal_elapsed INT UNSIGNED NULL,
	observed_kills JSON NULL
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_group_drop_members (
	group_key VARCHAR(128) NOT NULL,
	account_id BIGINT UNSIGNED NOT NULL,
	run_key VARCHAR(128) NOT NULL,
	PRIMARY KEY (group_key,account_id),
	UNIQUE KEY (account_id,run_key),
	FOREIGN KEY (account_id,run_key) REFERENCES op_runs(account_id,run_key) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_group_drop_items (
	group_key VARCHAR(128) NOT NULL PRIMARY KEY,
	items JSON NOT NULL,
	FOREIGN KEY (group_key) REFERENCES op_groups(group_key) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS op_group_festival_claims (
	group_key VARCHAR(128) NOT NULL,
	account_id BIGINT UNSIGNED NOT NULL,
	granted JSON NOT NULL,
	PRIMARY KEY (group_key, account_id),
	FOREIGN KEY (group_key,account_id) REFERENCES op_group_members(group_key,account_id) ON DELETE CASCADE
) ENGINE=InnoDB;

