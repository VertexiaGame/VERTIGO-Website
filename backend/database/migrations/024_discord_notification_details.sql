ALTER TABLE discord_notification_preferences
    ADD COLUMN include_preview BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE discord_notification_outbox
    ADD COLUMN actor_id INT NULL,
    ADD COLUMN details_json TEXT CHARACTER SET utf8mb4 NULL,
    ADD COLUMN preview_text TEXT CHARACTER SET utf8mb4 NULL;
