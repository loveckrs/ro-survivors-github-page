-- If ro_game cannot CREATE tables, run this once as an admin in ro_survivors.
CREATE TABLE IF NOT EXISTS moderation_accounts (
 account_id BIGINT UNSIGNED NOT NULL,
 kind ENUM('ban','mute') NOT NULL,
 reason VARCHAR(300) NOT NULL,
 expires_at DATETIME(3) NULL,
 PRIMARY KEY(account_id,kind),
 FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS moderation_notices (
 id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
 state ENUM('ok','info','warn','maintenance') NOT NULL,
 message VARCHAR(750) NOT NULL,
 announced_at DATETIME(3) NULL,
 updated_at DATETIME(3) NOT NULL DEFAULT (UTC_TIMESTAMP(3))
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS moderation_audit (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 account_id BIGINT UNSIGNED NULL,
 account_name VARCHAR(64) NULL,
 action VARCHAR(24) NOT NULL,
 reason VARCHAR(300) NOT NULL,
 message VARCHAR(750) NOT NULL DEFAULT '',
 expires_at DATETIME(3) NULL,
 created_at DATETIME(3) NOT NULL DEFAULT (UTC_TIMESTAMP(3)),
 INDEX moderation_audit_account(account_id,id)
) ENGINE=InnoDB;
