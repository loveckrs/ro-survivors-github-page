CREATE TABLE IF NOT EXISTS character_names (
 name VARCHAR(64) NOT NULL PRIMARY KEY,
 owner_key VARCHAR(80) NOT NULL,
 char_id VARCHAR(128) NOT NULL,
 UNIQUE KEY owner_character (owner_key,char_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
