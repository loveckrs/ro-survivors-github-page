-- If ro_game cannot CREATE tables, run this once as an admin in ro_survivors.
CREATE TABLE IF NOT EXISTS arena_group_finishes (
 group_key VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL PRIMARY KEY,
 host_account BIGINT UNSIGNED NOT NULL,
 eligible JSON NOT NULL,
 confirmations JSON NOT NULL,
 cleared BOOLEAN NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT (UTC_TIMESTAMP(3))
) ENGINE=InnoDB;
