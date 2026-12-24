CREATE TABLE discord_notification_evidence (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    created_at BIGINT NOT NULL,
    PRIMARY KEY (id),
    KEY discord_evidence_created (created_at)
) ENGINE=InnoDB;

CREATE TABLE discord_notification_evidence_chunks (
    evidence_id BIGINT UNSIGNED NOT NULL,
    file_index SMALLINT UNSIGNED NOT NULL,
    chunk_index SMALLINT UNSIGNED NOT NULL,
    filename VARCHAR(100) CHARACTER SET ascii NOT NULL,
    content MEDIUMBLOB NOT NULL,
    PRIMARY KEY (evidence_id, file_index, chunk_index),
    CONSTRAINT discord_evidence_chunks_fk FOREIGN KEY (evidence_id)
        REFERENCES discord_notification_evidence (id) ON DELETE CASCADE
) ENGINE=InnoDB;

ALTER TABLE discord_notification_outbox
    ADD COLUMN evidence_id BIGINT UNSIGNED NULL,
    ADD KEY discord_outbox_evidence (evidence_id),
    ADD CONSTRAINT discord_outbox_evidence_fk FOREIGN KEY (evidence_id)
        REFERENCES discord_notification_evidence (id);
