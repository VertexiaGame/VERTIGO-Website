package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"vertexia-frontend/backend/models"
)

func recordEconomyTransaction(ctx context.Context, tx *sql.Tx, event models.EconomyTransaction) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO economy_transactions (kind, actor_id, counterparty_id, item_id, serial, vertices, tickets)
		VALUES (?, ?, NULLIF(?, 0), NULLIF(?, 0), ?, ?, ?)`,
		event.Kind, event.Actor.ID, event.Counterparty.ID, event.ItemID, event.Serial, event.Vertices, event.Tickets)
	if missingTable(err) {
		return nil
	}
	return err
}

const openEconomyWallet = `NOT EXISTS (SELECT 1 FROM account_closures ac WHERE ac.user_id = u.id)`

func adminEconomySources(ctx context.Context, tx *sql.Tx, since time.Time) (string, []any, bool, error) {
	var market, trades, gifts, promos bool
	err := tx.QueryRowContext(ctx, `
		SELECT COUNT(CASE WHEN table_name = 'economy_transactions' THEN 1 END) > 0,
		       COUNT(CASE WHEN table_name = 'trade_offers' THEN 1 END) > 0,
		       COUNT(CASE WHEN table_name = 'shop_gifts' THEN 1 END) > 0,
		       COUNT(CASE WHEN table_name IN ('promo_codes', 'promo_code_redemptions') THEN 1 END) = 2
		FROM information_schema.tables
		WHERE table_schema = DATABASE()
		  AND table_name IN ('economy_transactions', 'trade_offers', 'shop_gifts', 'promo_codes', 'promo_code_redemptions')`).
		Scan(&market, &trades, &gifts, &promos)
	if err != nil {
		return "", nil, false, err
	}

	var sources []string
	if market {
		sources = append(sources, `SELECT e.kind, e.id, e.created_at, e.actor_id, e.counterparty_id, e.item_id,
			e.serial, e.vertices, e.tickets, 0 FROM economy_transactions e WHERE e.created_at >= ?`)
	}
	if trades {
		sources = append(sources, `SELECT 'trade', t.id, t.closed_at, t.sender_id, t.receiver_id, NULL,
			0, t.sender_vertices, 0, t.receiver_vertices
			FROM trade_offers t WHERE t.state = 'completed' AND t.closed_at >= ?`)
	}
	if gifts {
		sources = append(sources, `SELECT 'gift', g.id, g.created_at, g.sender_id, g.recipient_id, g.item_id,
			g.serial, 0, 0, 0 FROM shop_gifts g WHERE g.created_at >= ?`)
	}
	if promos {
		sources = append(sources, `SELECT 'redemption', r.promo_code_id, r.redeemed_at, r.user_id, NULL, p.item_id,
			0, p.vertices, p.tickets, 0 FROM promo_code_redemptions r
			JOIN promo_codes p ON p.id = r.promo_code_id WHERE r.redeemed_at >= ?`)
	}
	if len(sources) == 0 {
		return "", nil, market, nil
	}
	args := make([]any, len(sources))
	for i := range args {
		args[i] = since
	}
	query := `WITH activity (kind, id, created_at, actor_id, counterparty_id, item_id, serial, vertices, tickets,
		counterparty_vertices) AS (` + strings.Join(sources, " UNION ALL ") + ")"
	return query, args, market, nil
}

func (r *UserRepository) AdminEconomy(ctx context.Context, ticketsPerVertex, days, page int) (models.AdminEconomy, error) {
	var overview models.AdminEconomy
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return overview, err
	}
	defer tx.Rollback()

	overview.Days = days
	overview.TicketsPerVertex = ticketsPerVertex
	var since time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(GREATEST(u.bucks, 0)), 0), COALESCE(SUM(GREATEST(u.bits, 0)), 0),
		       COUNT(CASE WHEN u.bucks > 0 OR u.bits > 0 THEN 1 END), TIMESTAMPADD(DAY, ?, CURRENT_TIMESTAMP)
		FROM users u WHERE `+openEconomyWallet, -days).Scan(&overview.Vertices, &overview.Tickets, &overview.FundedWallets, &since)
	if err != nil {
		return overview, err
	}
	overview.Leaders, err = adminEconomyLeaders(ctx, tx, ticketsPerVertex)
	if err != nil {
		return overview, err
	}
	activity, args, tracking, err := adminEconomySources(ctx, tx, since)
	overview.MarketTracking = tracking
	if err != nil {
		return overview, err
	}
	if activity == "" {
		overview.Page, overview.Pages = 1, 1
		return overview, tx.Commit()
	}
	overview.Activity, err = adminEconomyTotals(ctx, tx, activity, args)
	if err != nil {
		return overview, err
	}
	var total int64
	for _, entry := range overview.Activity {
		total += entry.Count
	}
	const pageSize = 25
	overview.Pages = max(1, int((total+pageSize-1)/pageSize))
	overview.Page = min(max(1, page), overview.Pages)
	overview.Transactions, err = adminEconomyTransactions(ctx, tx, activity, append(args, pageSize, (overview.Page-1)*pageSize))
	if err != nil {
		return overview, err
	}
	return overview, tx.Commit()
}

func adminEconomyLeaders(ctx context.Context, tx *sql.Tx, rate int) ([]models.CurrencyLeader, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT u.id, u.username, u.bucks, u.bits, u.bucks * ? + u.bits AS balance
		FROM users u WHERE `+openEconomyWallet+`
		HAVING balance > 0 ORDER BY balance DESC, u.id LIMIT 10`, rate)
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

func adminEconomyTotals(ctx context.Context, tx *sql.Tx, activity string, args []any) (map[string]models.EconomyActivityTotal, error) {
	rows, err := tx.QueryContext(ctx, activity+`
		SELECT kind, COUNT(*), SUM(vertices), SUM(tickets) FROM activity GROUP BY kind`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	totals := make(map[string]models.EconomyActivityTotal)
	for rows.Next() {
		var kind string
		var total models.EconomyActivityTotal
		if err := rows.Scan(&kind, &total.Count, &total.Vertices, &total.Tickets); err != nil {
			return nil, err
		}
		totals[kind] = total
	}
	return totals, rows.Err()
}

func adminEconomyTransactions(ctx context.Context, tx *sql.Tx, activity string, args []any) ([]models.EconomyTransaction, error) {
	rows, err := tx.QueryContext(ctx, activity+`
		SELECT recent.kind, COALESCE(actor.id, 0), COALESCE(actor.username, ''),
		       COALESCE(peer.id, 0), COALESCE(peer.username, ''),
		       COALESCE(recent.item_id, 0), COALESCE(s.name, ''), recent.serial, recent.vertices,
		       recent.tickets, recent.counterparty_vertices, recent.created_at
		FROM (
			SELECT * FROM activity ORDER BY created_at DESC, kind, id DESC, actor_id DESC LIMIT ? OFFSET ?
		) recent
		LEFT JOIN users actor ON actor.id = recent.actor_id AND NOT EXISTS (
			SELECT 1 FROM account_closures ac WHERE ac.user_id = actor.id)
		LEFT JOIN users peer ON peer.id = recent.counterparty_id AND NOT EXISTS (
			SELECT 1 FROM account_closures ac WHERE ac.user_id = peer.id)
		LEFT JOIN shopitem s ON s.id = recent.item_id AND s.deleted = 0 AND s.approval_state = 'approved'
		ORDER BY recent.created_at DESC, recent.kind, recent.id DESC, recent.actor_id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var transactions []models.EconomyTransaction
	for rows.Next() {
		var event models.EconomyTransaction
		if err := rows.Scan(&event.Kind, &event.Actor.ID, &event.Actor.Username, &event.Counterparty.ID,
			&event.Counterparty.Username, &event.ItemID, &event.ItemName, &event.Serial, &event.Vertices,
			&event.Tickets, &event.CounterpartyVertices, &event.CreatedAt); err != nil {
			return nil, err
		}
		transactions = append(transactions, event)
	}
	return transactions, rows.Err()
}
