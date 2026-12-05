CREATE TABLE IF NOT EXISTS endless_progress (
 account_id BIGINT UNSIGNED NOT NULL,
 char_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 reached SMALLINT UNSIGNED NOT NULL DEFAULT 1,
 best SMALLINT UNSIGNED NOT NULL DEFAULT 0,
 earned BIGINT UNSIGNED NOT NULL DEFAULT 0,
 spent BIGINT UNSIGNED NOT NULL DEFAULT 0,
 upgrades JSON NOT NULL,
 skills JSON NOT NULL,
 floor_next SMALLINT UNSIGNED NOT NULL DEFAULT 1,
 floor_cards SMALLINT UNSIGNED NOT NULL DEFAULT 0,
 verified JSON NULL,
 PRIMARY KEY(account_id,char_id),
 FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;

-- Only authoritative replay results should ever be inserted here.
-- Client run summaries and account-save JSON are not ranked.
CREATE TABLE IF NOT EXISTS endless_verified_results (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 account_id BIGINT UNSIGNED NOT NULL,
 char_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 char_name VARCHAR(128) NOT NULL,
 job VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 score BIGINT UNSIGNED NOT NULL,
 wave SMALLINT UNSIGNED NOT NULL,
 verified_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP()),
 INDEX endless_verified_month (verified_at,job),
 INDEX endless_verified_char (account_id,char_id),
 FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;
