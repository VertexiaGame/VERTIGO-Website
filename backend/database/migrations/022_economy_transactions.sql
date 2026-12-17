CREATE TABLE IF NOT EXISTS economy_transactions (
    id BIGINT NOT NULL AUTO_INCREMENT,
    kind ENUM('purchase', 'resale', 'exchange') NOT NULL,
    actor_id INT DEFAULT NULL,
    counterparty_id INT DEFAULT NULL,
    item_id INT DEFAULT NULL,
    serial INT NOT NULL DEFAULT 0,
    vertices INT NOT NULL DEFAULT 0,
    tickets INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY economy_transaction_time (created_at, id),
    CONSTRAINT economy_transaction_actor FOREIGN KEY (actor_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT economy_transaction_counterparty FOREIGN KEY (counterparty_id) REFERENCES users (id) ON DELETE SET NULL
) ENGINE=InnoDB;

ALTER TABLE trade_offers ADD INDEX trade_completed_at (state, closed_at, id);
ALTER TABLE shop_gifts ADD INDEX shop_gifts_created_at (created_at, id);
ALTER TABLE promo_code_redemptions ADD INDEX promo_redemptions_redeemed_at (redeemed_at);
