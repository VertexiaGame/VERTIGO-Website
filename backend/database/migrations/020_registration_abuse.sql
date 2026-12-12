CREATE TABLE registration_throttles (
    scope VARBINARY(80) NOT NULL PRIMARY KEY,
    attempts SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    expires_at BIGINT UNSIGNED NOT NULL,
    INDEX idx_registration_throttles_expiry (expires_at)
) ENGINE=InnoDB;

ALTER TABLE registration_ips
    ADD COLUMN network_hash CHAR(64) DEFAULT NULL,
    ADD INDEX idx_registration_network_time (network_hash, created_at),
    ADD INDEX idx_registration_ip_time (ip_hash, created_at);

ALTER TABLE users
    ADD COLUMN registration_gmail VARBINARY(255) AS (
        CASE WHEN BINARY LOWER(SUBSTRING_INDEX(TRIM(mail), '@', -1)) IN ('gmail.com', 'googlemail.com')
        THEN REPLACE(LOWER(SUBSTRING_INDEX(SUBSTRING_INDEX(TRIM(mail), '@', 1), '+', 1)), '.', '')
        ELSE NULL END
    ) STORED,
    ADD INDEX idx_registration_gmail (registration_gmail);
