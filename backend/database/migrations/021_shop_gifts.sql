CREATE TABLE IF NOT EXISTS shop_gifts (
    id BIGINT NOT NULL AUTO_INCREMENT,
    item_id INT NOT NULL,
    serial INT NOT NULL DEFAULT 0,
    sender_id INT DEFAULT NULL,
    recipient_id INT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY shop_gifts_received (recipient_id, id),
    CONSTRAINT shop_gifts_sender FOREIGN KEY (sender_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT shop_gifts_recipient FOREIGN KEY (recipient_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB;
