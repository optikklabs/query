CREATE TABLE IF NOT EXISTS optikk.cli_auth_codes
  (
     id             BIGINT auto_increment PRIMARY KEY,
     code_hash      CHAR(64) NOT NULL,
     user_id        BIGINT NOT NULL,
     code_challenge CHAR(43) NOT NULL,
     redirect_uri   VARCHAR(255) NOT NULL,
     device_name    VARCHAR(128) NULL,
     consumed_at    DATETIME NULL,
     expires_at     DATETIME NOT NULL,
     created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
     UNIQUE KEY uq_cli_auth_code_hash (code_hash),
     INDEX idx_cli_auth_expires (expires_at)
  );
