CREATE TABLE IF NOT EXISTS local_api_metrics (
 day DATE NOT NULL,
 kind ENUM('crash','visit','env') NOT NULL,
 total BIGINT UNSIGNED NOT NULL DEFAULT 0,
 PRIMARY KEY(day,kind)
) ENGINE=InnoDB;
