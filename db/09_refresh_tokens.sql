CREATE TABLE IF NOT EXISTS optikk.refresh_tokens
  (
     id           BIGINT auto_increment PRIMARY KEY,
     user_id      BIGINT NOT NULL,
     family_id    CHAR(36) NOT NULL,
     token_hash   CHAR(64) NOT NULL,
     client_type  ENUM('web', 'cli') NOT NULL DEFAULT 'web',
     device_name  VARCHAR(128) NULL,
     last_ip      VARCHAR(45) NULL,
     last_used_at DATETIME NULL,
     expires_at     DATETIME NOT NULL,
     revoked_at     DATETIME NULL,
     revoked_reason ENUM('rotated', 'revoked') NULL,
     created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
     UNIQUE KEY uq_refresh_token_hash (token_hash),
     INDEX idx_refresh_user_client (user_id, client_type, revoked_at, expires_at),
     INDEX idx_refresh_family (family_id),
     INDEX idx_refresh_expires (expires_at)
  );
