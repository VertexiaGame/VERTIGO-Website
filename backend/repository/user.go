package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"vertexia-frontend/backend/config"
	"vertexia-frontend/backend/models"

	"github.com/go-sql-driver/mysql"
)

var ErrAdminPromotionForbidden = errors.New("you cannot grant this admin role")
var ErrAdminPromotionLowerRole = errors.New("this user already has a higher role")

type UserRepository struct {
	db                  *sql.DB
	registrationCleanup atomic.Int64
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

const userSelectFields = "id, username, displayname, mail, password, description, unikey, power, primary_clan, namecolor, custom_css, vermail, vermc, casom, bits, bucks, last_online, creation_date, views, feed_captchas, email_verify_token, email_verify_expiry, COALESCE(pronouns, ''), COALESCE(socials, ''), music_id, certified_creator, contributor_badge, disable_autoplay, reduced_motion, disable_bgdim, COALESCE(banner_effect, 'none'), banner_text_bg, COALESCE(banner_text_bg_color, 'F0F0F0'), COALESCE(banner_text_bg_border, 'A9A9A9'), COALESCE(banner_text_bg_text, '1A202C'), COALESCE(banner_text_bg_opacity, 78), hide_inventory, enable_oneko, disable_snow"

type scannable interface {
	Scan(dest ...any) error
}

func scanUser(s scannable) (*models.User, error) {
	var u models.User
	err := s.Scan(
		&u.ID, &u.Username, (*escapedText)(&u.DisplayName), &u.Mail, &u.Password,
		(*escapedText)(&u.Description), &u.Unikey, &u.Power, &u.PrimaryClan, &u.NameColor,
		&u.CustomCSS, &u.Vermail, &u.Vermc, &u.Casom, &u.Bits,
		&u.Bucks, &u.LastOnline, &u.CreationDate, &u.Views, &u.FeedCaptchas,
		&u.EmailVerifyToken, &u.EmailVerifyExpiry, (*escapedText)(&u.Pronouns), &u.Socials, &u.MusicID,
		&u.CertifiedCreator, &u.ContributorBadge, &u.DisableAutoplay, &u.ReducedMotion, &u.DisableBgdim, &u.BannerEffect, &u.BannerTextBg,
		&u.BannerTextBgColor, &u.BannerTextBgBorder, &u.BannerTextBgText, &u.BannerTextBgOpacity, &u.HideInventory,
		&u.EnableOneko, &u.DisableSnow,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	u.Socials = decodeStoredSocials(u.Socials)
	return &u, nil
}

func decodeStoredSocials(encoded string) string {
	var values map[string]string
	if err := json.Unmarshal([]byte(encoded), &values); err != nil {
		return encoded
	}
	for platform, value := range values {
		values[platform] = storedHTMLEntities.Replace(value)
	}
	decoded, err := json.Marshal(values)
	if err != nil {
		return encoded
	}
	return string(decoded)
}

func (r *UserRepository) GetByUsername(username string) (*models.User, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	return scanUser(r.db.QueryRow("SELECT "+userSelectFields+" FROM users WHERE username = ?", username))
}

func (r *UserRepository) GetByID(id int) (*models.User, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	return scanUser(r.db.QueryRow("SELECT "+userSelectFields+" FROM users WHERE id = ?", id))
}

func (r *UserRepository) GetUsernameColors(ctx context.Context, ids []int) (map[int]string, error) {
	colors := make(map[int]string)
	if len(ids) == 0 {
		return colors, nil
	}
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, namecolor FROM users WHERE id IN (?`+strings.Repeat(", ?", len(args)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			return nil, err
		}
		if color := models.UsernameColorFromStorage(value); color != "" {
			colors[id] = color
		}
	}
	return colors, rows.Err()
}

func (r *UserRepository) UpdateUsernameColor(ctx context.Context, userID int, color string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.ExecContext(ctx, "UPDATE users SET namecolor = ? WHERE id = ?", color, userID)
	return err
}

func (r *UserRepository) CurrencyLeaders(ctx context.Context, ticketsPerVertex int) ([]models.CurrencyLeader, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}

	err := r.db.QueryRowContext(ctx, `SELECT tickets_per_vertex FROM economy_reset_totals WHERE id = 1`).Scan(&ticketsPerVertex)
	if err != nil && !missingTable(err) && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT u.id, u.username, b.vertices, b.tickets, b.vertices * ? + b.tickets AS balance
		FROM economy_reset_balances b
		JOIN users u ON u.id = b.user_id
		JOIN economy_reset_run applied ON applied.id = 1
		WHERE NOT EXISTS (SELECT 1 FROM account_closures c WHERE c.user_id = u.id)
		  AND (b.vertices > 0 OR b.tickets > 0)
		HAVING balance > 0
		ORDER BY balance DESC, u.id ASC LIMIT 3`, ticketsPerVertex)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var leaders []models.CurrencyLeader
	for rows.Next() {
		var leader models.CurrencyLeader
		if err := rows.Scan(&leader.UserID, &leader.Username, &leader.Vertices, &leader.Tickets, &leader.Balance); err != nil {
			return nil, err
		}
		leaders = append(leaders, leader)
	}
	return leaders, rows.Err()
}

func (r *UserRepository) IncludedInEconomyReset(ctx context.Context, userID int) (bool, error) {
	if r.db == nil || userID <= 0 {
		return false, nil
	}

	var included bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM economy_reset_balances b
		JOIN economy_reset_run applied ON applied.id = 1
		WHERE b.user_id = ?
	)`, userID).Scan(&included)
	if missingTable(err) {
		return false, nil
	}
	return included, err
}

func missingTable(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1146
}

func (r *UserRepository) GetByEmail(email string) (*models.User, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	return scanUser(r.db.QueryRow("SELECT "+userSelectFields+" FROM users WHERE mail = ?", email))
}

func (r *UserRepository) GetByUnikey(unikey string) (*models.User, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	return scanUser(r.db.QueryRow("SELECT "+userSelectFields+" FROM users WHERE unikey = ?", unikey))
}

func (r *UserRepository) batchUsersByField(field string, values []string) ([]*models.User, error) {
	if r.db == nil {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(values))
	uniq := make([]any, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		uniq = append(uniq, v)
		if len(uniq) >= 128 {
			break
		}
	}
	if len(uniq) == 0 {
		return nil, nil
	}
	placeholders := strings.Repeat("?,", len(uniq))
	placeholders = strings.TrimSuffix(placeholders, ",")
	rows, err := r.db.Query("SELECT "+userSelectFields+" FROM users WHERE "+field+" IN ("+placeholders+")", uniq...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []*models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, nil
}

func (r *UserRepository) GetByUnikeys(unikeys []string) ([]*models.User, error) {
	return r.batchUsersByField("unikey", unikeys)
}

func (r *UserRepository) GetByUsernames(usernames []string) ([]*models.User, error) {
	return r.batchUsersByField("username", usernames)
}

func (r *UserRepository) SearchAdminUsers(search string, powerFilter int, limit, offset int) ([]*models.User, int, error) {
	if r.db == nil {
		return nil, 0, errors.New("database connection is offline")
	}

	search = strings.TrimSpace(search)

	var whereClauses []string
	var args []any

	if search != "" {
		searchPattern := "%" + search + "%"
		if id, err := strconv.Atoi(search); err == nil {
			whereClauses = append(whereClauses, "(username LIKE ? OR displayname LIKE ? OR mail LIKE ? OR id = ?)")
			args = append(args, searchPattern, searchPattern, searchPattern, id)
		} else {
			whereClauses = append(whereClauses, "(username LIKE ? OR displayname LIKE ? OR mail LIKE ?)")
			args = append(args, searchPattern, searchPattern, searchPattern)
		}
	}

	if powerFilter >= models.PowerMember || powerFilter == models.PowerAssetCreator {
		whereClauses = append(whereClauses, "power = ?")
		args = append(args, powerFilter)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	countQuery := "SELECT COUNT(*) FROM users " + whereSQL
	var total int
	err := r.db.QueryRow(countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, limit, offset)

	query := "SELECT " + userSelectFields + " FROM users " + whereSQL + " ORDER BY id ASC LIMIT ? OFFSET ?"

	rows, err := r.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}

	return users, total, nil
}

func (r *UserRepository) SearchUsers(query string, limit int) ([]*models.User, error) {
	if r.db == nil {
		return []*models.User{}, nil
	}

	query = strings.TrimSpace(query)
	if query == "" {
		return []*models.User{}, nil
	}

	if limit <= 0 || limit > 50 {
		limit = 10
	}

	pattern := "%" + query + "%"
	q := "SELECT " + userSelectFields + " FROM users WHERE (username LIKE ? OR displayname LIKE ?) ORDER BY CASE WHEN username = ? THEN 0 WHEN username LIKE ? THEN 1 ELSE 2 END, id ASC LIMIT ?"
	rows, err := r.db.Query(q, pattern, pattern, query, query+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, nil
}

func (r *UserRepository) DiscoverUsers(query, sort string, onlineOnly bool, limit, offset int) ([]*models.User, int, error) {
	if r.db == nil {
		return nil, 0, errors.New("database connection is offline")
	}

	query = strings.TrimSpace(query)
	if limit < 1 || limit > 48 {
		limit = 24
	}
	if offset < 0 {
		offset = 0
	}

	var whereClauses []string
	var args []any
	if query != "" {
		pattern := "%" + query + "%"
		whereClauses = append(whereClauses, "(username LIKE ? OR displayname LIKE ?)")
		args = append(args, pattern, pattern)
	}
	if onlineOnly {
		whereClauses = append(whereClauses, "last_online >= ?")
		args = append(args, time.Now().Add(-5*time.Minute))
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	var total int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM users "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	orderSQL := "last_online DESC, id DESC"
	orderArgs := append([]any{}, args...)
	switch sort {
	case "name":
		orderSQL = "LOWER(COALESCE(NULLIF(displayname, ''), username)) ASC, LOWER(username) ASC, id ASC"
	case "newest":
		orderSQL = "creation_date DESC, id DESC"
	case "oldest":
		orderSQL = "creation_date ASC, id ASC"
	case "relevance":
		if query != "" {
			orderSQL = "CASE WHEN username = ? THEN 0 WHEN displayname = ? THEN 1 WHEN username LIKE ? THEN 2 WHEN displayname LIKE ? THEN 3 ELSE 4 END, last_online DESC, id ASC"
			orderArgs = append(orderArgs, query, query, query+"%", query+"%")
		}
	}
	orderArgs = append(orderArgs, limit, offset)

	rows, err := r.db.Query("SELECT "+userSelectFields+" FROM users "+whereSQL+" ORDER BY "+orderSQL+" LIMIT ? OFFSET ?", orderArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	users := make([]*models.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (r *UserRepository) GetOnlineUserCount() (int, error) {
	if r.db == nil {
		return 0, errors.New("database connection is offline")
	}
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM users WHERE last_online >= ?", time.Now().Add(-5*time.Minute)).Scan(&count)
	return count, err
}

func (r *UserRepository) IsOldUsername(username string) (bool, error) {
	if r.db == nil {
		return false, nil
	}
	var exists bool
	err := r.db.QueryRow("SELECT EXISTS(SELECT 1 FROM oldusernames WHERE ousername = ?)", username).Scan(&exists)
	return exists, err
}

func (r *UserRepository) IsOldUsernameExceptUser(username string, userID int) (bool, error) {
	if r.db == nil {
		return false, nil
	}
	var exists bool
	err := r.db.QueryRow("SELECT EXISTS(SELECT 1 FROM oldusernames WHERE ousername = ? AND uid != ?)", username, userID).Scan(&exists)
	return exists, err
}

func (r *UserRepository) GetUsernameChangesLeft(userID int) (int, error) {
	if config.RateLimitsDisabled() {
		return -1, nil
	}
	if r.db == nil {
		return 0, nil
	}
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM oldusernames WHERE uid = ? AND creation_date > NOW() - INTERVAL 3 DAY", userID).Scan(&count)
	if err != nil {
		return 2, nil
	}
	left := 2 - count
	if left < 0 {
		left = 0
	}
	return left, nil
}

func (r *UserRepository) CreateUser(ctx context.Context, u *models.User, torsoColor, legColor string, identity RegistrationIdentity) error {
	if r.db == nil {
		return ErrRegistrationUnavailable
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := lockRegistrationScope(ctx, tx, "network:"+identity.NetworkHash, 60); err != nil {
		return err
	}
	if identity.Gmail != "" {
		if err := lockRegistrationScope(ctx, tx, "gmail:"+identity.MailboxHash, 60); err != nil {
			return err
		}
	}
	if err := checkRegistration(ctx, tx, u.Mail, identity); err != nil {
		return err
	}

	query := "INSERT INTO users (username, displayname, mail, password, description, unikey, power, primary_clan, namecolor, custom_css, vermail, vermc, casom, bits, bucks, last_online, creation_date, views, feed_captchas, pronouns, socials) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
	res, err := tx.ExecContext(ctx, query,
		u.Username, u.DisplayName, u.Mail, u.Password, u.Description,
		u.Unikey, u.Power, u.PrimaryClan, u.NameColor, u.CustomCSS,
		u.Vermail, u.Vermc, u.Casom, u.Bits, u.Bucks,
		u.LastOnline, u.CreationDate, u.Views, u.FeedCaptchas, u.Pronouns, u.Socials,
	)
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			if strings.Contains(duplicate.Message, "uniq_mail") {
				return ErrRegistrationEmailUsed
			}
			if strings.Contains(duplicate.Message, "uniq_username") {
				return ErrRegistrationUsername
			}
		}
		return err
	}
	lastID, err := res.LastInsertId()
	if err != nil {
		return err
	}

	avatarQuery := "INSERT INTO avatar (id, head_color, larm_color, rarm_color, torso_color, lleg_color, rleg_color, hat1, hat2, hat3, hat4, hat5, tool, shirt, tshirt, pants, face, head, larm, rarm, torso, lleg, rleg, light_color, light_intensity) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
	if _, err := tx.ExecContext(ctx, avatarQuery,
		lastID, models.DefaultHeadColor, models.DefaultHeadColor, models.DefaultHeadColor, torsoColor, legColor, legColor,
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, "ffffff", 100,
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "INSERT INTO registration_ips (ip_hash, network_hash, user_id) VALUES (?, ?, ?)", identity.IPHash, identity.NetworkHash, lastID); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	u.ID = int(lastID)
	return nil
}

func (r *UserRepository) UpdateLastOnline(userID int) error {
	if r.db == nil {
		return nil
	}
	_, err := r.db.Exec("UPDATE users SET last_online = ? WHERE id = ?", time.Now(), userID)
	return err
}

func (r *UserRepository) GetUserCount() (int, error) {
	if r.db == nil {
		return 0, nil
	}
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}

func (r *UserRepository) GetRecentUsers(excludeUsername string, limit int) ([]*models.User, error) {
	if r.db == nil {
		return nil, nil
	}
	query := "SELECT id, username, displayname FROM users WHERE username != ? ORDER BY last_online DESC LIMIT ?"
	rows, err := r.db.Query(query, excludeUsername, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Username, (*escapedText)(&u.DisplayName)); err != nil {
			return nil, err
		}
		users = append(users, &u)
	}
	return users, nil
}

func (r *UserRepository) GetUserSocialCounts(userID int) (int, int, int) {
	if r.db == nil {
		return 0, 0, 0
	}
	var friends, followers, following int
	_ = r.db.QueryRow("SELECT COUNT(*) FROM friends WHERE (uid = ? OR fid = ?) AND state = 'accepted'", userID, userID).Scan(&friends)
	followers, _ = r.GetFollowersCount(userID)
	_ = r.db.QueryRow("SELECT COUNT(*) FROM followers WHERE follower_id = ?", userID).Scan(&following)
	return friends, followers, following
}

func (r *UserRepository) GetForumActivityCounts(userID int) (threads, replies int, err error) {
	if r.db == nil || userID <= 0 {
		return 0, 0, errors.New("database connection or user unavailable")
	}
	err = r.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM forum_threads WHERE user_id = ?),
		(SELECT COUNT(*) FROM forum_replies WHERE user_id = ?)`,
		userID, userID).Scan(&threads, &replies)
	return threads, replies, err
}

func (r *UserRepository) GetFollowersCount(userID int) (int, error) {
	if r.db == nil {
		return 0, errors.New("database connection is offline")
	}
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM followers WHERE following_id = ?", userID).Scan(&count)
	return count, err
}

func (r *UserRepository) IsFollowing(userID, targetID int) (bool, error) {
	if r.db == nil {
		return false, errors.New("database connection is offline")
	}
	var following bool
	err := r.db.QueryRow("SELECT EXISTS(SELECT 1 FROM followers WHERE follower_id = ? AND following_id = ?)", userID, targetID).Scan(&following)
	return following, err
}

func (r *UserRepository) SetFollowing(userID, targetID int, follow bool) (bool, error) {
	if r.db == nil {
		return false, errors.New("database connection is offline")
	}
	if follow {
		result, err := r.db.Exec("INSERT INTO followers (follower_id, following_id) SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM followers WHERE follower_id = ? AND following_id = ?) ON DUPLICATE KEY UPDATE follower_id = follower_id", userID, targetID, userID, targetID)
		if err != nil {
			return false, err
		}
		affected, err := result.RowsAffected()
		return affected == 1, err
	}
	_, err := r.db.Exec("DELETE FROM followers WHERE follower_id = ? AND following_id = ?", userID, targetID)
	return false, err
}

func (r *UserRepository) GetFollowList(userID int, followers bool) ([]*models.FriendUserInfo, error) {
	if r.db == nil {
		return nil, errors.New("database connection is offline")
	}
	query := `SELECT u.id, u.username, COALESCE(NULLIF(u.displayname, ''), u.username)
		FROM followers f JOIN users u ON u.id = f.following_id
		WHERE f.follower_id = ? ORDER BY u.username ASC, u.id ASC`
	if followers {
		query = `SELECT u.id, u.username, COALESCE(NULLIF(u.displayname, ''), u.username)
			FROM followers f JOIN users u ON u.id = f.follower_id
			WHERE f.following_id = ? ORDER BY u.username ASC, u.id ASC`
	}
	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]*models.FriendUserInfo, 0)
	for rows.Next() {
		var user models.FriendUserInfo
		if err := rows.Scan(&user.UserID, &user.Username, (*escapedText)(&user.DisplayName)); err != nil {
			return nil, err
		}
		users = append(users, &user)
	}
	return users, rows.Err()
}

func (r *UserRepository) ChangeDisplayName(userID int, newDisplayName, oldDisplayName string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	if !config.RateLimitsDisabled() {
		var count int
		_ = tx.QueryRow("SELECT COUNT(*) FROM olddisplaynames WHERE uid = ? AND creation_date > NOW() - INTERVAL 7 DAY", userID).Scan(&count)
		if count >= 3 {
			tx.Rollback()
			return errors.New("You can only change your display name 3 times every 7 days")
		}
	}
	if _, err := tx.Exec("UPDATE users SET displayname = ? WHERE id = ?", html.EscapeString(newDisplayName), userID); err != nil {
		tx.Rollback()
		return err
	}
	_, _ = tx.Exec("INSERT INTO olddisplaynames (uid, odisplayname) VALUES (?, ?)", userID, html.EscapeString(oldDisplayName))
	return tx.Commit()
}

func (r *UserRepository) ChangeUsername(userID int, oldUsername, newUsername string, cost int) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var bucks int
	err = tx.QueryRow("SELECT bucks FROM users WHERE id = ? AND username = ? FOR UPDATE", userID, oldUsername).Scan(&bucks)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("User not found")
	}
	if err != nil {
		return err
	}
	if bucks < cost {
		return errors.New("You do not have enough Vertices (requires 100)")
	}
	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE username = ?)
		OR EXISTS(SELECT 1 FROM oldusernames WHERE ousername = ? AND uid != ?)`, newUsername, newUsername, userID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errors.New("Username is already taken")
	}
	if !config.RateLimitsDisabled() {
		var rateLimitCount int
		if err := tx.QueryRow("SELECT COUNT(*) FROM oldusernames WHERE uid = ? AND creation_date > NOW() - INTERVAL 3 DAY", userID).Scan(&rateLimitCount); err != nil {
			return err
		}
		if rateLimitCount >= 2 {
			return errors.New("You can only change your username 2 times every 3 days")
		}
	}
	if _, err := tx.Exec("UPDATE users SET username = ?, bucks = bucks - ? WHERE id = ?", newUsername, cost, userID); err != nil {
		return err
	}
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM oldusernames WHERE ousername = ? AND uid = ?)", oldUsername, userID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		_, err = tx.Exec("UPDATE oldusernames SET creation_date = NOW() WHERE uid = ? AND ousername = ?", userID, oldUsername)
	} else {
		_, err = tx.Exec("INSERT INTO oldusernames (uid, ousername) VALUES (?, ?)", userID, oldUsername)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *UserRepository) UpdatePassword(userID int, hashedPassword string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET password = ? WHERE id = ?", hashedPassword, userID)
	return err
}

func (r *UserRepository) UpdateBio(userID int, bio string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET description = ? WHERE id = ?", html.EscapeString(bio), userID)
	return err
}

func (r *UserRepository) UpdatePronouns(userID int, pronouns string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET pronouns = ? WHERE id = ?", html.EscapeString(pronouns), userID)
	return err
}

func (r *UserRepository) UpdateMusicID(userID int, trackID int64) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	var val any
	if trackID > 0 {
		val = trackID
	}
	_, err := r.db.Exec("UPDATE users SET music_id = ? WHERE id = ?", val, userID)
	return err
}

func (r *UserRepository) UpdatePersonalization(userID int, disableAutoplay, reducedMotion, disableBgdim, enableOneko bool, disableSnow *bool, customCSS string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	var cssVal any
	if customCSS != "" {
		cssVal = customCSS
	}
	_, err := r.db.Exec(`UPDATE users
		SET disable_autoplay = ?, reduced_motion = ?, disable_bgdim = ?, enable_oneko = ?,
		    disable_snow = COALESCE(?, disable_snow), custom_css = ?
		WHERE id = ?`, disableAutoplay, reducedMotion, disableBgdim, enableOneko, disableSnow, cssVal, userID)
	return err
}

func (r *UserRepository) UpdatePrivacy(userID int, hideInventory bool) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET hide_inventory = ? WHERE id = ?", hideInventory, userID)
	return err
}

func (r *UserRepository) UpdateBannerEffect(userID int, effect string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET banner_effect = ? WHERE id = ?", effect, userID)
	return err
}

func (r *UserRepository) UpdateBannerTextBg(userID int, enabled bool, color, border, text string, opacity int) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET banner_text_bg = ?, banner_text_bg_color = ?, banner_text_bg_border = ?, banner_text_bg_text = ?, banner_text_bg_opacity = ? WHERE id = ?", enabled, color, border, text, opacity, userID)
	return err
}

func (r *UserRepository) AdminSetUsername(userID int, username string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET username = ? WHERE id = ?", username, userID)
	return err
}

func (r *UserRepository) AdminSetDisplayName(userID int, displayName string) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET displayname = ? WHERE id = ?", html.EscapeString(displayName), userID)
	return err
}

func (r *UserRepository) SetCertifiedCreator(userID int, certified bool) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET certified_creator = ? WHERE id = ?", certified, userID)
	return err
}

func (r *UserRepository) SetContributorBadge(userID int, granted bool) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("UPDATE users SET contributor_badge = ? WHERE id = ?", granted, userID)
	return err
}

func (r *UserRepository) PromoteToAdmin(ctx context.Context, ownerID, targetID, rolePower int) error {
	if ownerID <= 0 || ownerID == targetID {
		return ErrAdminPromotionForbidden
	}
	if r.db == nil {
		return errors.New("database connection is offline")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var ownerPower int
	err = tx.QueryRowContext(ctx, "SELECT power FROM users WHERE id = ? FOR UPDATE", ownerID).Scan(&ownerPower)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAdminPromotionForbidden
	}
	if err != nil {
		return err
	}
	if !models.CanGrantAdminRole(ownerPower, rolePower) {
		return ErrAdminPromotionForbidden
	}

	var targetPower int
	if err := tx.QueryRowContext(ctx, "SELECT power FROM users WHERE id = ? FOR UPDATE", targetID).Scan(&targetPower); err != nil {
		return err
	}
	if targetPower == rolePower {
		return nil
	}
	if !models.CanPromoteAdminRole(targetPower, rolePower) {
		return ErrAdminPromotionLowerRole
	}

	if _, err := tx.ExecContext(ctx, "UPDATE users SET power = ? WHERE id = ?", rolePower, targetID); err != nil {
		return err
	}
	newRole := models.RoleDisplayName(rolePower)
	if _, err := insertModHistory(ctx, tx, targetID, ownerID, models.ActionGrantAdmin, "Promoted to "+newRole, "", models.StatusActive); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *UserRepository) UpdateSocials(ctx context.Context, userID int, changes map[string]string) error {
	if len(changes) == 0 {
		return nil
	}

	if r.db == nil {
		return errors.New("database connection is offline")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	var stored string
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(socials, '') FROM users WHERE id = ? FOR UPDATE", userID).Scan(&stored)
	if err != nil {
		return err
	}

	var socials map[string]string
	if stored != "" {
		if err := json.Unmarshal([]byte(stored), &socials); err != nil {
			return err
		}
	}

	if socials == nil {
		socials = make(map[string]string)
	}

	oldDiscordID := socials["discord_id"]
	for platform, value := range changes {
		if value == "" {
			delete(socials, platform)
		} else {
			socials[platform] = value
		}
	}

	// preferences belong to the verified discord account, changing/unlinking it cancels pending delivery and requires a fresh opt in
	if oldDiscordID != socials["discord_id"] {
		if _, err := tx.ExecContext(ctx, "DELETE FROM discord_notification_preferences WHERE user_id = ?", userID); err != nil && !missingTable(err) {
			return err
		}
	}

	data, err := json.Marshal(socials)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "UPDATE users SET socials = ? WHERE id = ?", string(data), userID); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *UserRepository) CreateRememberToken(userID int, tokenHash string, expiresAt time.Time) error {
	if r.db == nil {
		return errors.New("database connection is offline")
	}
	_, err := r.db.Exec("INSERT INTO remember_tokens (uid, thash, exp) VALUES (?, ?, ?)", userID, tokenHash, expiresAt)
	return err
}

func (r *UserRepository) GetRememberTokenExpiry(userID int, tokenHash string) (time.Time, error) {
	if r.db == nil {
		return time.Time{}, errors.New("database connection is offline")
	}
	var exp time.Time
	err := r.db.QueryRow("SELECT exp FROM remember_tokens WHERE uid = ? AND thash = ?", userID, tokenHash).Scan(&exp)
	return exp, err
}

func (r *UserRepository) DeleteRememberToken(tokenHash string) error {
	if r.db == nil {
		return nil
	}
	_, err := r.db.Exec("DELETE FROM remember_tokens WHERE thash = ?", tokenHash)
	return err
}

func (r *UserRepository) DeleteRememberTokensForUser(userID int) error {
	if r.db == nil {
		return nil
	}
	_, err := r.db.Exec("DELETE FROM remember_tokens WHERE uid = ?", userID)
	return err
}

func (r *UserRepository) UserExists(userID int) (bool, error) {
	if r.db == nil {
		return false, errors.New("database connection is offline")
	}
	var exists bool
	err := r.db.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE id = ?)", userID).Scan(&exists)
	return exists, err
}
