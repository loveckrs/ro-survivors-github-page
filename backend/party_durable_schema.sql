CREATE TABLE IF NOT EXISTS party_durable_rooms (
  group_key VARBINARY(128) PRIMARY KEY,
  leader_id BIGINT UNSIGNED NOT NULL,
  stage VARCHAR(128) NOT NULL,
  trip JSON NOT NULL,
  expires_at DATETIME(6) NOT NULL,
  ended_at DATETIME(6) NULL,
  KEY party_expiry (expires_at)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS party_durable_members (
  group_key VARBINARY(128) NOT NULL,
  account_id BIGINT UNSIGNED NOT NULL,
  profile JSON NOT NULL,
  run_key VARBINARY(128) NULL,
  char_id VARBINARY(128) NULL,
  writer VARBINARY(16) NULL,
  writer_tab VARBINARY(64) NULL,
  ticket VARBINARY(32) NULL,
  ticket_expiry DATETIME(6) NULL,
  snapshot JSON NULL,
  last_checkpoint DATETIME(6) NULL,
  PRIMARY KEY(group_key,account_id),
  KEY party_resume_lookup(account_id,char_id,last_checkpoint),
  FOREIGN KEY(group_key) REFERENCES party_durable_rooms(group_key) ON DELETE CASCADE,
  FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB;
