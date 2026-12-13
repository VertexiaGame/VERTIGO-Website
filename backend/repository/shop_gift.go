package repository

import (
	"context"
	"database/sql"
	"errors"

	"vertexia-frontend/backend/models"
)

func (r *ShopRepository) CanManageShopItem(ctx context.Context, itemID, userID int) (bool, error) {
	var allowed bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM shopitem s WHERE s.id = ? AND `+shopItemEditAccess+`)`,
		itemID, userID, userID, userID, models.ClanPermissionManageItems).Scan(&allowed)
	return allowed, err
}

func (r *ShopRepository) GiftItem(ctx context.Context, itemID, senderID int, username string) (string, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var item models.ShopItem
	var allowed bool
	err = tx.QueryRowContext(ctx, `
		SELECT s.deleted, s.approval_state, s.special, s.stock, s.original_stock, `+shopItemEditAccess+`
		FROM shopitem s WHERE s.id = ? FOR UPDATE`,
		senderID, senderID, senderID, models.ClanPermissionManageItems, itemID).
		Scan(&item.Deleted, &item.ApprovalState, &item.Special, &item.Stock, &item.OriginalStock, &allowed)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !item.CanBeGifted()) {
		return "", models.ErrGiftItemUnavailable
	}
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", models.ErrGiftPermission
	}
	if item.IsSpecial() {
		if err := r.specialAvailable(); err != nil {
			return "", err
		}
	}

	var recipientID int
	var recipientName string
	err = tx.QueryRowContext(ctx, `SELECT id, username FROM users WHERE username = ?`, username).
		Scan(&recipientID, &recipientName)
	if errors.Is(err, sql.ErrNoRows) {
		return "", models.ErrGiftRecipient
	}
	if err != nil {
		return "", err
	}
	if senderID == recipientID {
		return "", models.ErrGiftSelf
	}
	for _, id := range []int{min(senderID, recipientID), max(senderID, recipientID)} {
		var currentName string
		err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ? FOR UPDATE`, id).Scan(&currentName)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && id == recipientID && currentName != recipientName) {
			return "", models.ErrGiftRecipient
		}
		if err != nil {
			return "", err
		}
	}
	var unavailable bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM account_closures WHERE user_id IN (?, ?))
		    OR EXISTS(SELECT 1 FROM modhist m WHERE m.uid IN (?, ?) AND `+activeBanCondition+`)`,
		senderID, recipientID, senderID, recipientID).Scan(&unavailable)
	if err != nil {
		return "", err
	}
	if unavailable {
		return "", models.ErrGiftRecipient
	}
	if err := ensureCrateCopyAvailable(ctx, tx, recipientID, itemID); err != nil {
		if errors.Is(err, errShopOwned) {
			return "", models.ErrGiftAlreadyOwned
		}
		return "", err
	}
	copy, err := addShopCopy(ctx, tx, recipientID, itemID, models.BoughtViaAwarded, 0,
		item.Stock, item.OriginalStock, item.IsSpecial())
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO shop_gifts (item_id, serial, sender_id, recipient_id) VALUES (?, ?, ?, ?)`,
		itemID, copy.Serial, senderID, recipientID)
	if err != nil {
		return "", err
	}
	return recipientName, tx.Commit()
}

func (r *ShopRepository) ReceivedGifts(ctx context.Context, userID int, before int64, limit int) ([]models.ShopGift, error) {
	query := `
		SELECT g.id, g.item_id, g.serial, COALESCE(u.id, 0), COALESCE(u.username, ''),
		       COALESCE(s.name, ''), COALESCE(s.type, ''), g.created_at
		FROM shop_gifts g
		LEFT JOIN users u ON u.id = g.sender_id AND NOT EXISTS (
			SELECT 1 FROM account_closures c WHERE c.user_id = u.id
		)
		LEFT JOIN shopitem s ON s.id = g.item_id AND s.deleted = 0 AND s.approval_state = 'approved'
		WHERE g.recipient_id = ?`
	args := []any{userID}
	if before > 0 {
		query += ` AND g.id < ?`
		args = append(args, before)
	}
	rows, err := r.db.QueryContext(ctx, query+` ORDER BY g.id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var gifts []models.ShopGift
	for rows.Next() {
		var gift models.ShopGift
		if err := rows.Scan(&gift.ID, &gift.ItemID, &gift.Serial, &gift.SenderID, &gift.SenderName,
			&gift.ItemName, &gift.ItemType, &gift.ReceivedAt); err != nil {
			return nil, err
		}
		gifts = append(gifts, gift)
	}
	return gifts, rows.Err()
}
