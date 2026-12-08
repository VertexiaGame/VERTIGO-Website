ALTER TABLE promo_codes
    ADD COLUMN max_uses INT DEFAULT NULL CHECK (max_uses > 0),
    ADD COLUMN end_date DATE DEFAULT NULL,
    ADD COLUMN claims BIGINT NOT NULL DEFAULT 0;

UPDATE promo_codes p
SET claims = (SELECT COUNT(*) FROM promo_code_redemptions r WHERE r.promo_code_id = p.id);

ALTER TABLE promo_code_redemptions
    DROP FOREIGN KEY redemption_code;

ALTER TABLE promo_code_redemptions
    ADD CONSTRAINT redemption_code FOREIGN KEY (promo_code_id) REFERENCES promo_codes (id) ON DELETE CASCADE;
