CREATE TABLE IF NOT EXISTS normal_replays (
    account_id BIGINT UNSIGNED NOT NULL,
    run_key VARCHAR(128) NOT NULL,
    specification JSON NOT NULL,
    playback JSON NULL,
    trace JSON NULL,
    state ENUM('open','queued','running','verified','rejected','failed') NOT NULL DEFAULT 'open',
    attempt INT UNSIGNED NOT NULL DEFAULT 0,
    retry_at DATETIME(6) NULL,
    KEY normal_replay_queue(state,retry_at),
    PRIMARY KEY(account_id,run_key),
    FOREIGN KEY(account_id,run_key) REFERENCES op_runs(account_id,run_key) ON DELETE CASCADE
) ENGINE=InnoDB;
