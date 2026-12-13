package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrRegistrationUnavailable = errors.New("registration is temporarily unavailable. Please try again later")
	ErrRegistrationEmailUsed   = errors.New("this email is already associated with an account")
	ErrRegistrationUsername    = errors.New("username is already taken")
)

type RegistrationLimitError struct {
	RetryAfter int64
}

func (*RegistrationLimitError) Error() string {
	return "network limit for new accounts reached"
}

type RegistrationIdentity struct {
	IPHash      string
	NetworkHash string
	Gmail       string
	MailboxHash string
}

func lockRegistrationScope(ctx context.Context, tx *sql.Tx, scope string, seconds int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO registration_throttles (scope, expires_at)
		VALUES (?, UNIX_TIMESTAMP() + ?)
		ON DUPLICATE KEY UPDATE expires_at = GREATEST(expires_at, VALUES(expires_at))`, scope, seconds)
	return err
}

func (r *UserRepository) ConsumeRegistrationProof(ctx context.Context, signature string, expiresAt int64) (bool, error) {
	if r.db == nil {
		return false, ErrRegistrationUnavailable
	}

	now := time.Now().Unix()
	lastCleanup := r.registrationCleanup.Load()
	if now-lastCleanup >= 60 && r.registrationCleanup.CompareAndSwap(lastCleanup, now) {
		if _, err := r.db.ExecContext(ctx, "DELETE FROM registration_throttles WHERE expires_at <= UNIX_TIMESTAMP() ORDER BY expires_at LIMIT 1000"); err != nil {
			return false, err
		}
	}

	_, err := r.db.ExecContext(ctx, "INSERT INTO registration_throttles (scope, expires_at) VALUES (?, ?)", "proof:"+signature, expiresAt)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return false, nil
	}
	return err == nil, err
}

type registrationQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (r *UserRepository) CheckRegistration(ctx context.Context, email string, identity RegistrationIdentity) error {
	if r.db == nil {
		return ErrRegistrationUnavailable
	}
	return checkRegistration(ctx, r.db, email, identity)
}

func checkRegistration(ctx context.Context, db registrationQuerier, email string, identity RegistrationIdentity) error {
	query := "SELECT 1 FROM users WHERE mail = ?"
	args := []any{email}
	if identity.Gmail != "" {
		query += " UNION ALL SELECT 1 FROM users WHERE registration_gmail = ?"
		args = append(args, identity.Gmail)
	}
	var exists int
	err := db.QueryRowContext(ctx, query+" LIMIT 1", args...).Scan(&exists)
	if err == nil {
		return ErrRegistrationEmailUsed
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var retryAfter int64
	err = db.QueryRowContext(ctx, `SELECT CAST(UNIX_TIMESTAMP(created_at) AS SIGNED) + 86400 - UNIX_TIMESTAMP() FROM (
		(SELECT created_at FROM registration_ips WHERE network_hash = ? ORDER BY created_at DESC LIMIT 3)
		UNION ALL
		(SELECT created_at FROM registration_ips WHERE ip_hash = ? AND network_hash IS NULL ORDER BY created_at DESC LIMIT 3)
	) recent ORDER BY created_at DESC LIMIT 1 OFFSET 2`, identity.NetworkHash, identity.IPHash).Scan(&retryAfter)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if retryAfter > 0 {
		return &RegistrationLimitError{RetryAfter: retryAfter}
	}
	return nil
}
