CREATE TABLE IF NOT EXISTS account_recovery (
 account_id BIGINT UNSIGNED PRIMARY KEY,
 state ENUM('set','declined') NOT NULL,
 answer_hash VARBINARY(60) NULL,
 started_at DATETIME NULL,
 attempts TINYINT UNSIGNED NOT NULL DEFAULT 0,
 FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS account_recovery_tickets (
 account_id BIGINT UNSIGNED PRIMARY KEY,
 token_hash BINARY(32) NOT NULL UNIQUE,
 expires_at DATETIME NOT NULL,
 FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS account_recovery_sources (
 source_hash BINARY(32) PRIMARY KEY,
 started_at DATETIME NOT NULL,
 attempts TINYINT UNSIGNED NOT NULL,
 INDEX (started_at)
) ENGINE=InnoDB;
