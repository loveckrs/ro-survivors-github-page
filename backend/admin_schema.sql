CREATE TABLE IF NOT EXISTS player_reports (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 reporter_id BIGINT UNSIGNED NOT NULL,
 target_id BIGINT UNSIGNED NOT NULL,
 reporter_character VARCHAR(128) NOT NULL,
 target_character VARCHAR(128) NOT NULL,
 reason VARCHAR(128) NOT NULL,
 state ENUM('open','reviewed','dismissed') NOT NULL DEFAULT 'open',
 created_at DATETIME(3) NOT NULL DEFAULT (UTC_TIMESTAMP(3)),
 reviewed_at DATETIME(3) NULL,
 INDEX report_pair(reporter_id,target_id,created_at)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS player_report_limits (
 reporter_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
 until_at DATETIME NOT NULL DEFAULT (UTC_TIMESTAMP())
) ENGINE=InnoDB;
