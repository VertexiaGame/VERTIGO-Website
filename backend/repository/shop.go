package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"vertexia-frontend/backend/models"
)

type ShopRepository struct {
	db              *sql.DB
	specialSetupErr error
}

const shopCreatorName = `CASE WHEN s.creator_type = 'clan'
	THEN COALESCE(NULLIF(cl.name, ''), 'Clan')
	ELSE COALESCE(u.username, 'VERTEXIA') END`

const shopCreatorJoins = `
	LEFT JOIN users u ON s.cid = u.id AND s.creator_type = 'user'
	LEFT JOIN clans cl ON s.cid = cl.id AND s.creator_type = 'clan'`

func NewShopRepository(db *sql.DB) *ShopRepository {
	r := &ShopRepository{db: db}
	if db != nil {
		r.specialSetupErr = r.backfillMissingSpecialCopies()
		if r.specialSetupErr != nil {
			log.Printf("Special item backfill failed: %v", r.specialSetupErr)
		}
	}
	return r
}

func (r *ShopRepository) scanShopItem(scanner interface{ Scan(dest ...any) error }) (*models.ShopItem, error) {
	var item models.ShopItem
	var transform sql.NullString
	err := scanner.Scan(
		&item.ID,
		&item.CID,
		&item.CreatorType,
		&item.CreatorName,
		&item.Name,
		&item.Description,
		&item.Type,
		&item.Bucks,
		&item.Bits,
		&item.Special,
		&item.Stock,
		&item.Deleted,
		&item.UGC,
		&item.ApprovalState,
		&item.OnSale,
		&item.OriginalTitle,
		&item.OriginalDescription,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.OriginalStock,
		&item.RAP,
		&item.OffSale,
		&transform,
		&item.MediaRevision,
	)
	if err != nil {
		return nil, err
	}
	if transform.Valid {
		item.Transform = transform.String
	}

	normType, typeName := models.NormalizeShopCategory(item.Type)
	if normType != "all" {
		item.Type = normType
		item.TypeName = typeName
	} else {
		item.TypeName = "Item"
	}

	if item.CreatorName == "" {
		item.CreatorName = "VERTEXIA"
	}

	return &item, nil
}

func shopTypeCondition(cat string) string {
	switch cat {
	case "hat":
		return "LOWER(s.type) IN ('hat', 'hats')"
	case "faces":
		return "LOWER(s.type) IN ('face', 'faces')"
	case "shirts":
		return "LOWER(s.type) IN ('shirt', 'shirts')"
	case "tshirts":
		return "LOWER(s.type) IN ('tshirt', 'tshirts')"
	case "pants":
		return "LOWER(s.type) IN ('pants', 'pant')"
	case "gear":
		return "LOWER(s.type) IN ('gear', 'tool', 'tools')"
	default:
		return ""
	}
}

func (r *ShopRepository) buildWhereClause(filter *models.ShopFilter) (string, []any) {
	whereClauses := []string{"s.deleted = 0", "s.offsale != 'true'",
		"(s.onsale != 'false' OR (s.special = 'true' AND s.original_stock > 0 AND s.stock <= 0 AND s.approval_state = 'approved'))"}
	var args []any

	if filter.Search != "" {
		pattern := "%" + filter.Search + "%"
		whereClauses = append(whereClauses, "(s.name LIKE ? OR s.description LIKE ?)")
		args = append(args, pattern, pattern)
	}

	cat, _ := models.NormalizeShopCategory(filter.Category)
	if strings.EqualFold(filter.Category, "special") {
		whereClauses = append(whereClauses, "s.special = 'true' AND s.approval_state = 'approved'")
	} else if cond := shopTypeCondition(cat); cond != "" {
		whereClauses = append(whereClauses, cond)
	}

	rawCurr := strings.ToLower(filter.Currency)
	if rawCurr != "" && rawCurr != "all" {
		tokens := strings.Split(rawCurr, ",")
		var currConditions []string
		for _, tok := range tokens {
			tok = strings.TrimSpace(tok)
			switch tok {
			case "free":
				currConditions = append(currConditions, "(s.bucks = 0 AND s.bits = 0)")
			case "bucks", "vertices":
				currConditions = append(currConditions, "s.bucks > 0")
			case "bits", "tickets":
				currConditions = append(currConditions, "s.bits > 0")
			}
		}
		if len(currConditions) > 0 {
			whereClauses = append(whereClauses, "("+strings.Join(currConditions, " OR ")+")")
		}
	}

	if filter.MinPrice > 0 {
		whereClauses = append(whereClauses, "(s.bucks >= ? OR s.bits >= ?)")
		args = append(args, filter.MinPrice, filter.MinPrice)
	}

	if filter.MaxPrice > 0 {
		whereClauses = append(whereClauses, "((s.bucks <= ? AND s.bucks > 0) OR (s.bits <= ? AND s.bits > 0) OR (s.bucks = 0 AND s.bits = 0))")
		args = append(args, filter.MaxPrice, filter.MaxPrice)
	}

	if filter.Creator != "" {
		whereClauses = append(whereClauses, "(u.username LIKE ? OR cl.name LIKE ? OR s.cid = ?)")
		creatorID, _ := strconv.Atoi(filter.Creator)
		creatorName := "%" + filter.Creator + "%"
		args = append(args, creatorName, creatorName, creatorID)
	}

	return "WHERE " + strings.Join(whereClauses, " AND "), args
}

func (r *ShopRepository) buildOrderBy(sort string) string {
	switch strings.ToLower(sort) {
	case "oldest":
		return "ORDER BY s.createdat ASC, s.id ASC"
	case "price_asc":
		return "ORDER BY (s.bucks + s.bits) ASC, s.id ASC"
	case "price_desc":
		return "ORDER BY (s.bucks + s.bits) DESC, s.id DESC"
	case "popular", "bestselling":
		return "ORDER BY s.rap DESC, s.id DESC"
	default:
		return "ORDER BY s.createdat DESC, s.id DESC"
	}
}

func (r *ShopRepository) GetItems(filter *models.ShopFilter) ([]*models.ShopItem, int, error) {
	if r.db == nil {
		return []*models.ShopItem{}, 0, nil
	}

	whereSQL, args := r.buildWhereClause(filter)
	orderBySQL := r.buildOrderBy(filter.Sort)

	countQuery := `SELECT COUNT(*) FROM shopitem s` + shopCreatorJoins + " " + whereSQL

	var total int
	err := r.db.QueryRow(countQuery, args...).Scan(&total)
	if err != nil {
		log.Printf("ShopRepository query error: %v", err)
		return r.fallbackGetItemsFromShopTable(filter)
	}

	offset := (filter.Page - 1) * filter.Limit
	if offset < 0 {
		offset = 0
	}

	selectQuery := fmt.Sprintf(`
		SELECT s.id, s.cid, s.creator_type, `+shopCreatorName+` AS creator_name,
		       s.name, COALESCE(s.description, '') AS description, s.type, s.bucks, s.bits, s.special,
		       s.stock, s.deleted, s.ugc, s.approval_state, s.onsale, s.originaltitle, s.originaldescription,
		       s.createdat, s.updatedat, s.original_stock, s.rap, s.offsale, s.transform, s.media_revision
		FROM shopitem s
		`+shopCreatorJoins+`
		%s %s LIMIT ? OFFSET ?`, whereSQL, orderBySQL)

	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, filter.Limit, offset)

	rows, err := r.db.Query(selectQuery, queryArgs...)
	if err != nil {
		log.Printf("ShopRepository select query error: %v", err)
		return []*models.ShopItem{}, 0, err
	}
	defer rows.Close()

	var items []*models.ShopItem
	for rows.Next() {
		item, err := r.scanShopItem(rows)
		if err != nil {
			log.Printf("ShopRepository scan error: %v", err)
			return []*models.ShopItem{}, 0, err
		}
		items = append(items, item)
	}

	return items, total, nil
}

func (r *ShopRepository) fallbackGetItemsFromShopTable(filter *models.ShopFilter) ([]*models.ShopItem, int, error) {
	if strings.EqualFold(filter.Category, "special") {
		return []*models.ShopItem{}, 0, nil
	}
	whereClauses := []string{"1=1"}
	var args []any

	if filter.Search != "" {
		pattern := "%" + filter.Search + "%"
		whereClauses = append(whereClauses, "(s.name LIKE ? OR s.description LIKE ?)")
		args = append(args, pattern, pattern)
	}

	cat, _ := models.NormalizeShopCategory(filter.Category)
	if cond := shopTypeCondition(cat); cond != "" {
		whereClauses = append(whereClauses, cond)
	}

	whereSQL := "WHERE " + strings.Join(whereClauses, " AND ")
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM shop s LEFT JOIN users u ON s.creator_id = u.id %s`, whereSQL)

	var total int
	if err := r.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return []*models.ShopItem{}, 0, nil
	}

	offset := (filter.Page - 1) * filter.Limit
	if offset < 0 {
		offset = 0
	}

	selectQuery := fmt.Sprintf(`
		SELECT s.id, COALESCE(s.creator_id, 0) AS cid, 'user' AS creator_type, COALESCE(u.username, 'VERTEXIA') AS creator_name,
		       s.name, COALESCE(s.description, '') AS description, s.type, 0 AS bucks, 0 AS bits,
		       'false' AS special, 0 AS stock, 0 AS deleted, 'false' AS ugc, 'approved' AS approval_state,
		       'true' AS onsale, NULL AS originaltitle, NULL AS originaldescription, NOW() AS createdat, NOW() AS updatedat,
		       0 AS original_stock, 0 AS rap, 'false' AS offsale, NULL AS transform, '' AS media_revision
		FROM shop s
		LEFT JOIN users u ON s.creator_id = u.id
		%s ORDER BY s.id DESC LIMIT ? OFFSET ?`, whereSQL)

	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, filter.Limit, offset)

	rows, err := r.db.Query(selectQuery, queryArgs...)
	if err != nil {
		return []*models.ShopItem{}, 0, nil
	}
	defer rows.Close()

	var items []*models.ShopItem
	for rows.Next() {
		item, err := r.scanShopItem(rows)
		if err == nil {
			items = append(items, item)
		}
	}

	return items, total, nil
}

const shopClanAccess = `(c.owner_id = ? OR EXISTS (
	SELECT 1 FROM clan_members m
	JOIN clan_roles r ON r.id = m.role_id AND r.clan_id = m.clan_id
	WHERE m.clan_id = c.id AND m.user_id = ? AND (r.permissions & ?) <> 0
))`

const shopItemEditAccess = `((s.creator_type = 'user' AND s.cid = ?) OR
	(s.creator_type = 'clan' AND EXISTS (
		SELECT 1 FROM clans c WHERE c.id = s.cid AND ` + shopClanAccess + `
	)))`

func (r *ShopRepository) GetItemCreationClans(userID int) ([]models.Clan, error) {
	if r.db == nil {
		return nil, nil
	}
	rows, err := r.db.Query(`SELECT c.id, c.name FROM clans c WHERE `+shopClanAccess+` ORDER BY c.name, c.id`,
		userID, userID, models.ClanPermissionCreateItems)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var clans []models.Clan
	for rows.Next() {
		var clan models.Clan
		if err := rows.Scan(&clan.ID, &clan.Name); err != nil {
			return nil, err
		}
		clans = append(clans, clan)
	}
	return clans, rows.Err()
}

func (r *ShopRepository) Create(userID, clanID int, name, description, itemType string, bucks, bits int, transform string, stock int, offSale, postToDiscord bool) (int, error) {
	if r.db == nil {
		return 0, errors.New("database connection is offline")
	}
	special := "false"
	if stock > 0 {
		if err := r.specialAvailable(); err != nil {
			return 0, err
		}
		special = "true"
	}

	var transformArg any
	if transform != "" {
		transformArg = transform
	}
	now := time.Now()
	const insert = `INSERT INTO shopitem (cid, creator_type, name, description, type, bucks, bits, special, stock, deleted, ugc, approval_state, onsale, createdat, updatedat, original_stock, rap, offsale, transform, post_to_discord) `
	const itemValues = `?, ?, ?, ?, ?, ?, ?, 0, 'true', 'pending', 'false', ?, ?, ?, 0, ?, ?, ?`
	values := []any{name, description, itemType, bucks, bits, special, stock, now, now, stock, strconv.FormatBool(offSale), transformArg, postToDiscord}
	query := insert + `VALUES (?, 'user', ` + itemValues + `)`
	args := append([]any{userID}, values...)
	if clanID > 0 {
		query = insert + `SELECT c.id, 'clan', ` + itemValues + ` FROM clans c WHERE c.id = ? AND ` + shopClanAccess
		args = append(values, clanID, userID, userID, models.ClanPermissionCreateItems)
	}
	result, err := r.db.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	if clanID > 0 {
		count, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if count == 0 {
			return 0, models.ErrShopClanPermission
		}
	}
	itemID, err := result.LastInsertId()
	return int(itemID), err
}

func (r *ShopRepository) GetByCreator(cid int) ([]*models.ShopItem, error) {
	return r.listCreatorItems(`s.cid = ? AND s.creator_type = 'user'`, cid)
}

func (r *ShopRepository) GetEditableItems(userID int) ([]*models.ShopItem, error) {
	return r.listCreatorItems(shopItemEditAccess, userID, userID, userID, models.ClanPermissionManageItems)
}

func (r *ShopRepository) listCreatorItems(condition string, args ...any) ([]*models.ShopItem, error) {
	if r.db == nil {
		return nil, nil
	}

	query := shopItemSelect + ` WHERE s.deleted = 0 AND ` + condition + ` ORDER BY s.createdat DESC, s.id DESC`
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []*models.ShopItem
	for rows.Next() {
		item, err := r.scanShopItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ShopRepository) GetApprovalQueue(category string, limit, offset int) ([]*models.ShopItem, int, error) {
	if r.db == nil {
		return nil, 0, errors.New("database connection is offline")
	}

	where := `WHERE s.deleted = 0 AND s.approval_state = 'pending'`
	var args []any
	if cat, _ := models.NormalizeShopCategory(category); cat != "all" {
		if cond := shopTypeCondition(cat); cond != "" {
			where += ` AND ` + cond
		}
	}

	var total int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM shopitem s `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT s.id, s.cid, s.creator_type, ` + shopCreatorName + ` AS creator_name,
		       s.name, COALESCE(s.description, '') AS description, s.type, s.bucks, s.bits, s.special,
		       s.stock, s.deleted, s.ugc, s.approval_state, s.onsale, s.originaltitle, s.originaldescription,
		       s.createdat, s.updatedat, s.original_stock, s.rap, s.offsale, s.transform, s.media_revision
		FROM shopitem s
		` + shopCreatorJoins + `
		` + where + ` ORDER BY s.createdat ASC, s.id ASC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []*models.ShopItem
	for rows.Next() {
		item, err := r.scanShopItem(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, nil
}

func (r *ShopRepository) UpdateApproval(id int, state, revision string, fromApproved bool) (bool, error) {
	if r.db == nil {
		return false, errors.New("database connection is offline")
	}

	approved := state == models.ShopApprovalApproved
	currentState := "approval_state NOT IN ('approved', 'declined', 'rejected')"
	if fromApproved {
		currentState = "approval_state = 'approved'"
	}
	tx, err := r.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(
		`UPDATE shopitem SET approval_state = ?, onsale = ?, updatedat = ?, post_to_discord = post_to_discord AND ?
		WHERE id = ? AND deleted = 0 AND media_revision = ? AND `+currentState,
		state, strconv.FormatBool(approved), time.Now(), approved, id, revision,
	)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if changed == 0 {
		return false, models.ErrShopReviewChanged
	}

	var announce bool
	if approved {
		result, err := tx.Exec(`UPDATE shopitem SET post_to_discord = FALSE WHERE id = ? AND post_to_discord = TRUE`, id)
		if err != nil {
			return false, err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		announce = changed == 1
	}
	return announce, tx.Commit()
}

func (r *ShopRepository) DeletePending(id, cid int, creatorType string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}

	_, err := r.db.Exec(
		`DELETE FROM shopitem WHERE id = ? AND cid = ? AND creator_type = ? AND approval_state = 'pending' AND deleted = 0`,
		id, cid, creatorType,
	)
	return err
}

const shopItemSelect = `
		SELECT s.id, s.cid, s.creator_type, ` + shopCreatorName + ` AS creator_name,
		       s.name, COALESCE(s.description, '') AS description, s.type, s.bucks, s.bits, s.special,
		       s.stock, s.deleted, s.ugc, s.approval_state, s.onsale, s.originaltitle, s.originaldescription,
		       s.createdat, s.updatedat, s.original_stock, s.rap, s.offsale, s.transform, s.media_revision
		FROM shopitem s
	` + shopCreatorJoins

const shopItemLookup = shopItemSelect + ` WHERE s.id = ? AND s.deleted = 0`

func (r *ShopRepository) GetItemByID(id int) (*models.ShopItem, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}

	row := r.db.QueryRow(shopItemSelect+` WHERE s.id = ? AND s.deleted IN (0, ?)`, id, models.ShopItemVaulted)
	item, err := r.scanShopItem(row)
	if item != nil && item.Deleted == models.ShopItemVaulted {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		fallbackQuery := `
			SELECT s.id, COALESCE(s.creator_id, 0) AS cid, 'user' AS creator_type, COALESCE(u.username, 'VERTEXIA') AS creator_name,
			       s.name, COALESCE(s.description, '') AS description, s.type, 0 AS bucks, 0 AS bits,
			       'false' AS special, 0 AS stock, 0 AS deleted, 'false' AS ugc, 'approved' AS approval_state,
			       'true' AS onsale, NULL AS originaltitle, NULL AS originaldescription, NOW() AS createdat, NOW() AS updatedat,
			       0 AS original_stock, 0 AS rap, 'false' AS offsale, NULL AS transform, '' AS media_revision
			FROM shop s
			LEFT JOIN users u ON s.creator_id = u.id
			WHERE s.id = ?`
		legacy, err := r.scanShopItem(r.db.QueryRow(fallbackQuery, id))
		if err == nil {
			legacy.Legacy = true
		}
		return legacy, err
	}

	return item, nil
}

func (r *ShopRepository) GetEditableItem(id, userID int, admin bool) (*models.ShopItem, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}

	query, args := shopItemLookup, []any{id}
	if admin {
		query = shopItemSelect + ` WHERE s.id = ? AND (s.deleted = 0 OR (s.deleted = ? AND s.special = 'true'))`
		args = append(args, models.ShopItemVaulted)
	} else {
		query += ` AND ` + shopItemEditAccess
		args = append(args, userID, userID, userID, models.ClanPermissionManageItems)
	}
	item, err := r.scanShopItem(r.db.QueryRow(query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

func (r *ShopRepository) UpdateDetails(ctx context.Context, userID int, item, updated *models.ShopItem, admin bool) (bool, error) {
	query := `UPDATE shopitem s SET name = ?, description = ?, bucks = ?, bits = ?, offsale = ?, updatedat = ?`
	args := []any{updated.Name, updated.Description, updated.Bucks, updated.Bits, updated.OffSale, time.Now()}
	if updated.MediaRevision != item.MediaRevision {
		query += `, media_revision = ?`
		args = append(args, updated.MediaRevision)
		if !admin {
			query += `, approval_state = 'pending', onsale = 'false'`
		}
	}
	ownerChanged := updated.CID != item.CID || updated.CreatorType != item.CreatorType
	exec := r.db.ExecContext
	var tx *sql.Tx
	if ownerChanged {
		if !admin {
			return false, models.ErrShopOwnerNotFound
		}
		var ownerQuery string
		switch updated.CreatorType {
		case "user":
			ownerQuery = `SELECT id FROM users WHERE id = ?
				AND NOT EXISTS (SELECT 1 FROM account_closures WHERE user_id = users.id) FOR UPDATE`
		case "clan":
			ownerQuery = `SELECT id FROM clans WHERE id = ? FOR UPDATE`
		default:
			return false, models.ErrShopOwnerNotFound
		}
		var err error
		tx, err = r.db.BeginTx(ctx, nil)
		if err != nil {
			return false, err
		}
		defer tx.Rollback()
		var ownerID int
		if err = tx.QueryRowContext(ctx, ownerQuery, updated.CID).Scan(&ownerID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, models.ErrShopOwnerNotFound
			}
			return false, err
		}
		query += `, cid = ?, creator_type = ?`
		args = append(args, updated.CID, updated.CreatorType)
		exec = tx.ExecContext
	}
	deleted := 0
	if admin && item.Deleted == models.ShopItemVaulted {
		deleted = models.ShopItemVaulted
	}
	query += ` WHERE id = ? AND cid = ? AND creator_type = ? AND deleted = ? AND media_revision = ?
		   AND BINARY name = BINARY ? AND BINARY COALESCE(description, '') = BINARY ? AND bucks = ? AND bits = ? AND offsale = ?`
	args = append(args, item.ID, item.CID, item.CreatorType, deleted, item.MediaRevision, item.Name, item.Description, item.Bucks, item.Bits, item.OffSale)
	if !admin {
		query += ` AND ` + shopItemEditAccess
		args = append(args, userID, userID, userID, models.ClanPermissionManageItems)
	}
	result, err := exec(ctx, query, args...)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	if tx != nil {
		err = tx.Commit()
	}
	return err == nil, err
}

func (r *ShopRepository) GetRelatedItems(item *models.ShopItem, limit int) ([]*models.ShopItem, error) {
	if item == nil {
		return nil, nil
	}
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	if limit <= 0 {
		limit = 6
	}
	if limit > 12 {
		limit = 12
	}
	normType, _ := models.NormalizeShopCategory(item.Type)
	whereSQL, args := r.buildWhereClause(&models.ShopFilter{Category: normType})
	whereSQL += " AND s.id != ? AND s.approval_state = 'approved'"
	args = append(args, item.ID)
	if normType == "all" {
		whereSQL += " AND LOWER(s.type) = LOWER(?)"
		args = append(args, item.Type)
	}
	selectQuery := fmt.Sprintf(`
		SELECT s.id, s.cid, s.creator_type, `+shopCreatorName+` AS creator_name,
		       s.name, COALESCE(s.description, '') AS description, s.type, s.bucks, s.bits, s.special,
		       s.stock, s.deleted, s.ugc, s.approval_state, s.onsale, s.originaltitle, s.originaldescription,
		       s.createdat, s.updatedat, s.original_stock, s.rap, s.offsale, s.transform, s.media_revision
		FROM shopitem s
		`+shopCreatorJoins+`
		%s
		ORDER BY (s.cid = ? AND s.creator_type = ?) DESC, s.createdat DESC, s.id DESC
		LIMIT ?`, whereSQL)
	args = append(args, item.CID, item.CreatorType, limit)
	rows, err := r.db.Query(selectQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []*models.ShopItem
	for rows.Next() {
		it, err := r.scanShopItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *ShopRepository) HasItem(userID, itemID int) bool {
	if r.db == nil || userID <= 0 || itemID <= 0 {
		return false
	}
	var cnt int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM crate WHERE uid = ? AND iid = ?`, userID, itemID).Scan(&cnt)
	if err != nil {
		err2 := r.db.QueryRow(`SELECT COUNT(*) FROM inventory WHERE user_id = ? AND item_id = ?`, userID, itemID).Scan(&cnt)
		if err2 != nil {
			return false
		}
		return cnt > 0
	}
	return cnt > 0
}

func (r *ShopRepository) IsEquipped(userID, itemID int, itemType string) bool {
	if r.db == nil || userID <= 0 || itemID <= 0 {
		return false
	}
	avatarRepo := &AvatarRepository{db: r.db}
	av, err := avatarRepo.GetAvatar(userID)
	if err != nil || av == nil {
		return false
	}
	norm, _ := models.NormalizeShopCategory(itemType)
	switch norm {
	case "hat":
		return av.Hat1 == itemID || av.Hat2 == itemID || av.Hat3 == itemID || av.Hat4 == itemID || av.Hat5 == itemID
	case "faces":
		return av.Face == itemID
	case "shirts":
		return av.Shirt == itemID
	case "tshirts":
		return av.TShirt == itemID
	case "pants":
		return av.Pants == itemID
	case "gear":
		return av.Tool == itemID
	default:
		return false
	}
}

func (r *ShopRepository) GetSalesCount(itemID int) int {
	if r.db == nil || itemID <= 0 {
		return 0
	}
	var cnt int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM crate WHERE iid = ?`, itemID).Scan(&cnt)
	if err != nil {
		_ = r.db.QueryRow(`SELECT COUNT(*) FROM inventory WHERE item_id = ?`, itemID).Scan(&cnt)
	}
	return cnt
}

func (r *ShopRepository) GetCrateEntry(userID, itemID int) (bool, error) {
	if r.db == nil {
		return false, errors.New("database connection is offline")
	}
	var cnt int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM crate WHERE uid = ? AND iid = ?`, userID, itemID).Scan(&cnt)
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

func (r *ShopRepository) GrantItem(userID, itemID int, bv string, aid int, price int) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	if bv == "" {
		bv = "awarded"
	}
	if _, ok := map[string]bool{"trade": true, "free": true, "vertices": true, "tickets": true, "awarded": true}[bv]; !ok {
		bv = "awarded"
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var special bool
	err = tx.QueryRow(`SELECT special = 'true' FROM shopitem WHERE id = ? FOR UPDATE`, itemID).Scan(&special)
	if errors.Is(err, sql.ErrNoRows) || special {
		return errors.New("item cannot be granted")
	}
	if err != nil {
		return err
	}
	if err := ensureCrateCopyAvailable(context.Background(), tx, userID, itemID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO crate (iid, uid, bv, aid, price, date) VALUES (?, ?, ?, ?, ?, NOW())`,
		itemID, userID, bv, aid, price); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *ShopRepository) PurchaseItem(userID, itemID int, currency string, expectedPrice ...int) (*models.Crate, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	if userID <= 0 || itemID <= 0 {
		return nil, errors.New("invalid id")
	}
	currency = strings.ToLower(strings.TrimSpace(currency))
	if currency == "bucks" {
		currency = "vertices"
	}
	if currency == "bits" {
		currency = "tickets"
	}

	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var bucksPrice, bitsPrice int
	var deleted int
	var onsale, offsale, special string
	var approval string
	var stock, originalStock int
	var creatorID int
	var creatorType string
	err = tx.QueryRow(`SELECT bucks, bits, deleted, onsale, offsale, approval_state, stock, original_stock, cid, creator_type, special FROM shopitem WHERE id = ? FOR UPDATE`, itemID).Scan(&bucksPrice, &bitsPrice, &deleted, &onsale, &offsale, &approval, &stock, &originalStock, &creatorID, &creatorType, &special)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("item not found")
		}
		return nil, err
	}
	if deleted != 0 {
		return nil, errors.New("item not found")
	}
	if onsale == "false" || offsale == "true" {
		return nil, errors.New("item is offsale")
	}
	if approval != "approved" {
		return nil, errors.New("item is not approved for sale")
	}
	if special == "true" {
		if err := r.specialAvailable(); err != nil {
			return nil, err
		}
	}
	if (originalStock > 0 && stock <= 0) || (special == "true" && originalStock <= 0) {
		return nil, errors.New("item is out of stock")
	}

	if err := ensureCrateCopyAvailable(context.Background(), tx, userID, itemID); err != nil {
		return nil, err
	}

	isFree := bucksPrice == 0 && bitsPrice == 0
	if len(expectedPrice) > 0 {
		var currentPrice int
		switch currency {
		case models.BoughtViaVertices:
			currentPrice = bucksPrice
		case models.BoughtViaTickets:
			currentPrice = bitsPrice
		default:
			if !isFree {
				return nil, models.ErrShopPriceChanged
			}
		}
		if expectedPrice[0] != currentPrice {
			return nil, models.ErrShopPriceChanged
		}
	}
	hasBucksPrice := bucksPrice > 0
	hasBitsPrice := bitsPrice > 0
	var bv string
	var price int
	var deductBucks, deductBits int

	if isFree {
		bv = models.BoughtViaFree
		price = 0
		if currency != "" && currency != "free" && currency != models.BoughtViaFree {
			return nil, errors.New("this item is free")
		}
	} else if hasBucksPrice && hasBitsPrice {
		if currency == "" {
			return nil, errors.New("choose currency: vertices or tickets")
		}
		switch currency {
		case models.BoughtViaVertices:
			bv = models.BoughtViaVertices
			price = bucksPrice
			deductBucks = bucksPrice
		case models.BoughtViaTickets:
			bv = models.BoughtViaTickets
			price = bitsPrice
			deductBits = bitsPrice
		default:
			return nil, errors.New("invalid currency: choose vertices or tickets")
		}
	} else if hasBucksPrice {
		if currency != "" && currency != models.BoughtViaVertices {
			return nil, errors.New("this item can only be purchased with vertices")
		}
		bv = models.BoughtViaVertices
		price = bucksPrice
		deductBucks = bucksPrice
	} else {
		if currency != "" && currency != models.BoughtViaTickets {
			return nil, errors.New("this item can only be purchased with tickets")
		}
		bv = models.BoughtViaTickets
		price = bitsPrice
		deductBits = bitsPrice
	}

	var curBucks, curBits int
	err = tx.QueryRow(`SELECT bucks, bits FROM users WHERE id = ? FOR UPDATE`, userID).Scan(&curBucks, &curBits)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}
	if deductBucks > 0 && curBucks < deductBucks {
		return nil, errors.New("insufficient vertices")
	}
	if deductBits > 0 && curBits < deductBits {
		return nil, errors.New("insufficient tickets")
	}

	if deductBucks > 0 {
		_, err = tx.Exec(`UPDATE users SET bucks = bucks - ? WHERE id = ?`, deductBucks, userID)
		if err != nil {
			return nil, err
		}
	}
	if deductBits > 0 {
		_, err = tx.Exec(`UPDATE users SET bits = bits - ? WHERE id = ?`, deductBits, userID)
		if err != nil {
			return nil, err
		}
	}

	if creatorType == "user" && creatorID > 0 {
		if deductBucks > 0 {
			_, err = tx.Exec(`UPDATE users SET bucks = bucks + ? WHERE id = ?`, deductBucks, creatorID)
			if err != nil {
				return nil, err
			}
		}
		if deductBits > 0 {
			_, err = tx.Exec(`UPDATE users SET bits = bits + ? WHERE id = ?`, deductBits, creatorID)
			if err != nil {
				return nil, err
			}
		}
	}

	crate, err := addShopCopy(context.Background(), tx, userID, itemID, bv, price, stock, originalStock, special == "true")
	if err != nil {
		return nil, err
	}
	if price > 0 {
		err := recordEconomyTransaction(context.Background(), tx, models.EconomyTransaction{
			Kind: models.EconomyPurchase, Actor: models.EconomyParty{ID: userID},
			ItemID: itemID, Serial: crate.Serial, Vertices: int64(deductBucks), Tickets: int64(deductBits),
		})
		if err != nil {
			return nil, err
		}
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return crate, nil
}

var (
	errShopOutOfStock = errors.New("item is out of stock")
	errShopOwned      = errors.New("already owned")
)

func hasCrateCopy(ctx context.Context, tx *sql.Tx, userID, itemID int) (bool, error) {
	var id int
	err := tx.QueryRowContext(ctx, `SELECT id FROM crate WHERE uid = ? AND iid = ? LIMIT 1 FOR UPDATE`, userID, itemID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func ensureCrateCopyAvailable(ctx context.Context, tx *sql.Tx, userID, itemID int) error {
	owned, err := hasCrateCopy(ctx, tx, userID, itemID)
	if owned {
		return errShopOwned
	}
	return err
}

func addShopCopy(ctx context.Context, tx *sql.Tx, userID, itemID int, via string, price, stock, originalStock int, special bool) (*models.Crate, error) {
	if originalStock > 0 {
		res, err := tx.ExecContext(ctx, `UPDATE shopitem SET stock = stock - 1 WHERE id = ? AND stock > 0`, itemID)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return nil, errShopOutOfStock
		}
	}

	res, err := tx.ExecContext(ctx, `INSERT INTO crate (iid, uid, bv, aid, price, date) VALUES (?, ?, ?, 0, ?, NOW())`, itemID, userID, via, price)
	if err != nil {
		return nil, err
	}
	lastID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	crate := &models.Crate{}
	if special {
		crate.Serial = originalStock - stock + 1
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_special_copies (crate_id, item_id, serial) VALUES (?, ?, ?)`, lastID, itemID, crate.Serial); err != nil {
			return nil, err
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT id, iid, uid, bv, aid, price, date FROM crate WHERE id = ?`, lastID).
		Scan(&crate.ID, &crate.IID, &crate.UID, &crate.BV, &crate.AID, &crate.Price, &crate.Date); err != nil {
		return nil, err
	}
	return crate, nil
}
