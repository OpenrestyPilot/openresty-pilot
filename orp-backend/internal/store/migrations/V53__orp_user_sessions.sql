CREATE TABLE IF NOT EXISTS orp_user_session (
  token_hash CHAR(64) NOT NULL PRIMARY KEY,
  username VARCHAR(128) NOT NULL,
  client_ip VARCHAR(45) NOT NULL DEFAULT '',
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  last_seen_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  expires_at DATETIME(6) NOT NULL,
  revoked_at DATETIME(6) NULL,
  KEY idx_orp_user_session_online (revoked_at, expires_at, last_seen_at),
  KEY idx_orp_user_session_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
