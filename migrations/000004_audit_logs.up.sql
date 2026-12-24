CREATE TABLE audit_logs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at DATETIME(3) NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL,
  action VARCHAR(64) NOT NULL,
  resource_type VARCHAR(32) NOT NULL,
  resource_id BIGINT UNSIGNED NOT NULL,
  request_id VARCHAR(64) NOT NULL,
  result VARCHAR(16) NOT NULL,
  FOREIGN KEY(user_id) REFERENCES users(id),
  INDEX idx_actor_time(user_id,created_at),
  INDEX idx_request(request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
