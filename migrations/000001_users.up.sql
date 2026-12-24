CREATE TABLE users (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  username VARCHAR(64) NOT NULL UNIQUE,
  password_hash VARCHAR(100) NOT NULL,
  nickname VARCHAR(80) NOT NULL DEFAULT '',
  role ENUM('admin','user') NOT NULL DEFAULT 'user',
  status ENUM('enabled','disabled') NOT NULL DEFAULT 'enabled',
  token_version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  last_login_at DATETIME(3) NULL,
  INDEX idx_role_status(role,status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
