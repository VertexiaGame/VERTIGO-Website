CREATE TABLE IF NOT EXISTS discord_notification_preferences (
    user_id INT NOT NULL,
    kind VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    discord_id VARCHAR(20) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    mode ENUM('always','allow','mute') NOT NULL DEFAULT 'always',
    timezone VARCHAR(128) NOT NULL DEFAULT 'UTC',
    start_minute SMALLINT UNSIGNED NOT NULL DEFAULT 480,
    end_minute SMALLINT UNSIGNED NOT NULL DEFAULT 1320,
    outside_hours ENUM('skip','defer') NOT NULL DEFAULT 'skip',
    PRIMARY KEY (user_id, kind),
    KEY discord_notification_kind (kind, user_id),
    CONSTRAINT discord_notification_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS discord_notification_outbox (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id INT NOT NULL,
    kind VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    discord_id VARCHAR(20) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    path VARCHAR(512) NOT NULL,
    created_at BIGINT NOT NULL,
    next_attempt BIGINT NOT NULL,
    attempts SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    lease_until BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    KEY discord_notification_due (next_attempt, id),
    KEY discord_notification_subscription (user_id, kind),
    CONSTRAINT discord_notification_subscription_fk FOREIGN KEY (user_id, kind)
        REFERENCES discord_notification_preferences (user_id, kind) ON DELETE CASCADE
) ENGINE=InnoDB;
