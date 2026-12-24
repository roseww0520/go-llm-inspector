CREATE TABLE models (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  provider_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(128) NOT NULL,
  code VARCHAR(128) COLLATE utf8mb4_0900_bin NOT NULL,
  display_name VARCHAR(128) NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  support_stream BOOLEAN NOT NULL DEFAULT FALSE,
  context_window INT UNSIGNED NOT NULL DEFAULT 0,
  max_output_tokens INT UNSIGNED NOT NULL DEFAULT 0,
  description VARCHAR(512) NOT NULL DEFAULT '',
  FOREIGN KEY(provider_id) REFERENCES providers(id),
  UNIQUE KEY uq_provider_code(provider_id,code),
  INDEX idx_enabled(enabled,provider_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
