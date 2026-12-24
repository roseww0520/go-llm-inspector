CREATE TABLE charges (
 ref VARCHAR(96) PRIMARY KEY,
 user_id BIGINT UNSIGNED NOT NULL,
 model_id BIGINT UNSIGNED NOT NULL,
 code VARCHAR(128) NOT NULL,
 state VARCHAR(16) NOT NULL,
 micros BIGINT NOT NULL,
 tokens BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL,
 INDEX idx_charge_user(user_id,created_at)
) ENGINE=InnoDB;
