package repository

import (
	"context"
	"database/sql"
	"errors"

	"vertexia-frontend/backend/models"
)

func (r *UserRepository) EconomyResetTotals(ctx context.Context, defaultRate int) (models.EconomyResetTotals, error) {
	var totals models.EconomyResetTotals
	err := r.db.QueryRowContext(ctx, `SELECT vertices, tickets, specials, tickets_per_vertex
		FROM economy_reset_totals WHERE id = 1`).Scan(&totals.Vertices, &totals.Tickets, &totals.Specials, &totals.TicketsPerVertex)
	if !missingTable(err) && !errors.Is(err, sql.ErrNoRows) {
		return totals, err
	}

	totals.TicketsPerVertex = defaultRate
	err = r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(GREATEST(vertices, 0)), 0),
		COALESCE(SUM(GREATEST(tickets, 0)), 0), (SELECT COUNT(*) FROM economy_reset_vault_copies)
		FROM economy_reset_balances`).Scan(&totals.Vertices, &totals.Tickets, &totals.Specials)
	return totals, err
}

func (r *UserRepository) EconomyResetWallet(ctx context.Context, userID int) (vertices, tickets, specials int64, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT GREATEST(vertices, 0), GREATEST(tickets, 0),
		(SELECT COUNT(*) FROM economy_reset_vault_copies WHERE owner_id = b.user_id)
		FROM economy_reset_balances b WHERE user_id = ?`, userID).Scan(&vertices, &tickets, &specials)
	return
}

func (r *UserRepository) HasUnwatchedEconomyResetIntro(ctx context.Context, userID int) (bool, error) {
	if r.db == nil || userID <= 0 {
		return false, nil
	}

	var unwatched bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM economy_reset_balances b
		JOIN economy_reset_run applied ON applied.id = 1
		WHERE b.user_id = ? AND NOT EXISTS (
			SELECT 1 FROM economy_reset_intro_completions c WHERE c.user_id = b.user_id
		)
	)`, userID).Scan(&unwatched)
	if missingTable(err) {
		return false, nil
	}
	return unwatched, err
}

func (r *UserRepository) CompleteEconomyResetIntro(ctx context.Context, userID int) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO economy_reset_intro_completions (user_id, completed_at)
		SELECT b.user_id, UTC_TIMESTAMP(6) FROM economy_reset_balances b
		JOIN economy_reset_run applied ON applied.id = 1
		WHERE b.user_id = ?
		ON DUPLICATE KEY UPDATE completed_at = economy_reset_intro_completions.completed_at`, userID)
	return err
}
