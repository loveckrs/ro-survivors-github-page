CREATE TABLE IF NOT EXISTS friends (
 user_id BIGINT UNSIGNED NOT NULL,
 friend_id BIGINT UNSIGNED NOT NULL,
 user_name VARCHAR(255) NOT NULL,
 friend_name VARCHAR(255) NOT NULL,
 affinity INT NOT NULL DEFAULT 0,
 created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY (user_id, friend_id),
 KEY idx_friends_reverse (friend_id),
 CHECK (user_id < friend_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
