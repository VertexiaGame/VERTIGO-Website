package repository

import (
	"context"
	"errors"

	"vertexia-frontend/backend/models"
)

func (r *ShopRepository) VaultedSpecials(ctx context.Context, itemID, limit, offset int) ([]models.VaultedSpecial, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	rows, err := r.db.QueryContext(ctx, `SELECT v.item_id, s.name, s.type, v.original_supply,
		(SELECT COUNT(*) FROM economy_reset_vault_copies c WHERE c.item_id = v.item_id),
		s.deleted = ? AND s.special = 'true', v.released_at IS NOT NULL
		FROM economy_reset_vault_items v JOIN shopitem s ON s.id = v.item_id
		WHERE (? = 0 OR v.item_id = ?)
		ORDER BY s.deleted = ? DESC, v.item_id DESC LIMIT ? OFFSET ?`, models.ShopItemVaulted, itemID, itemID, models.ShopItemVaulted, limit, offset)
	if missingTable(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []models.VaultedSpecial
	for rows.Next() {
		var item models.VaultedSpecial
		if err := rows.Scan(&item.ID, (*escapedText)(&item.Name), &item.Type, &item.OriginalSupply, &item.ArchivedCopies, &item.Vaulted, &item.Released); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ShopRepository) VaultedCopies(ctx context.Context, itemID, limit, offset int) ([]models.VaultedCopy, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT c.crate_id, c.serial, c.owner_id, COALESCE(u.username, '')
		FROM economy_reset_vault_copies c LEFT JOIN users u ON u.id = c.owner_id
		WHERE c.item_id = ? ORDER BY c.serial IS NULL, c.serial, c.crate_id LIMIT ? OFFSET ?`, itemID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var copies []models.VaultedCopy
	for rows.Next() {
		var copy models.VaultedCopy
		if err := rows.Scan(&copy.CrateID, &copy.Serial, &copy.OwnerID, &copy.Username); err != nil {
			return nil, err
		}
		copies = append(copies, copy)
	}
	return copies, rows.Err()
}

func (r *ShopRepository) ReleaseVaultedSpecial(ctx context.Context, itemID, stock int) (bool, error) {
	if err := r.specialAvailable(); err != nil {
		return false, err
	}
	result, err := r.db.ExecContext(ctx, `UPDATE shopitem s JOIN economy_reset_vault_items v ON v.item_id = s.id
		SET s.deleted = 0, s.stock = ?, s.original_stock = ?, s.offsale = 'false',
		    s.onsale = IF(s.approval_state = 'approved', 'true', 'false'),
		    s.approval_state = IF(s.approval_state = 'approved', 'approved', 'pending'),
		    s.updatedat = NOW(), v.released_at = UTC_TIMESTAMP(6)
		WHERE s.id = ? AND s.special = 'true' AND s.deleted = ? AND v.released_at IS NULL`,
		stock, stock, itemID, models.ShopItemVaulted)
	if missingTable(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}
