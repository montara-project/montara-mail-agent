package repositories

import (
	"context"
	"database/sql"
	"errors"

	"montara-mail-agent/api/internal/models"

	"github.com/google/uuid"
)

// WalletRepository keeps the IDR wallet a subscription renews from: the
// balance, the audit ledger, and the top-ups that fill it.
type WalletRepository struct{ BaseRepository }

// Balance returns the user's wallet balance, 0 before the first top-up.
func (r *WalletRepository) Balance(ctx context.Context, userID uuid.UUID) (int64, error) {
	var b int64
	err := r.queryRowContext(ctx,
		`SELECT COALESCE((SELECT balance_idr FROM wallet_balances WHERE user_id = $1), 0)`, userID,
	).Scan(&b)
	return b, err
}

const walletTopupColumns = `
	id, created_at, user_id, amount_idr, status, reference_id, pay_url, paid_at`

func scanWalletTopup(row rowScanner) (models.WalletTopup, error) {
	var t models.WalletTopup
	err := row.Scan(&t.ID, &t.CreatedAt, &t.UserID, &t.AmountIDR, &t.Status,
		&t.ReferenceID, &t.PayURL, &t.PaidAt)
	return t, translateNotFound("wallet_topups", err)
}

// CreateTopup inserts a pending wallet top-up.
func (r *WalletRepository) CreateTopup(ctx context.Context, t models.WalletTopup) error {
	_, err := r.execContext(ctx, `
		INSERT INTO wallet_topups (id, user_id, amount_idr, status, reference_id)
		VALUES ($1, $2, $3, $4, $5)`,
		t.ID, t.UserID, t.AmountIDR, models.TopupStatusPending, t.ReferenceID)
	return err
}

// SetTopupPayment stores the BorderPay checkout URL of a pending top-up.
func (r *WalletRepository) SetTopupPayment(ctx context.Context, id uuid.UUID, payURL string) error {
	_, err := r.execContext(ctx, `UPDATE wallet_topups SET pay_url = $2 WHERE id = $1`, id, payURL)
	return err
}

// MarkTopupPaidAndCredit flips a pending wallet top-up to paid and credits
// the wallet and the ledger in one transaction, the token top-up flow's
// idempotency pattern: a replay finds the status already paid and reports
// false, so the money is credited exactly once.
func (r *WalletRepository) MarkTopupPaidAndCredit(ctx context.Context, referenceID string) (models.WalletTopup, bool, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return models.WalletTopup{}, false, err
	}
	defer tx.Rollback()

	var t models.WalletTopup
	err = tx.QueryRowContext(ctx, `
		UPDATE wallet_topups SET status = $2, paid_at = now()
		WHERE reference_id = $1 AND status = $3
		RETURNING `+walletTopupColumns,
		referenceID, models.TopupStatusPaid, models.TopupStatusPending,
	).Scan(&t.ID, &t.CreatedAt, &t.UserID, &t.AmountIDR, &t.Status, &t.ReferenceID, &t.PayURL, &t.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return models.WalletTopup{}, false, nil
	}
	if err != nil {
		return models.WalletTopup{}, false, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO wallet_balances (user_id, balance_idr) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE
		SET balance_idr = wallet_balances.balance_idr + $2, updated_at = now()`,
		t.UserID, t.AmountIDR,
	); err != nil {
		return models.WalletTopup{}, false, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO wallet_transactions (user_id, kind, amount_idr, reference_type, reference_id, note)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		t.UserID, models.WalletKindTopup, t.AmountIDR, "wallet_topup", t.ID, "Wallet top-up",
	); err != nil {
		return models.WalletTopup{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return models.WalletTopup{}, false, err
	}
	return t, true, nil
}

// TopupByIDForUser returns one wallet top-up by id, only when it belongs to
// userID — the invoice page's read.
func (r *WalletRepository) TopupByIDForUser(ctx context.Context, id, userID uuid.UUID) (models.WalletTopup, error) {
	return scanWalletTopup(r.queryRowContext(ctx, `
		SELECT `+walletTopupColumns+` FROM wallet_topups WHERE id = $1 AND user_id = $2`,
		id, userID,
	))
}

// ListTopupsByUser returns one page of userID's wallet top-ups, newest first.
func (r *WalletRepository) ListTopupsByUser(ctx context.Context, userID uuid.UUID, offset, limit int) ([]models.WalletTopup, error) {
	rows, err := r.queryContext(ctx, `SELECT `+walletTopupColumns+` FROM wallet_topups
		WHERE user_id = $1 ORDER BY created_at DESC, id DESC OFFSET $2 LIMIT $3`,
		userID, offset, limit)
	if err != nil {
		return nil, err
	}
	return collectRows(rows, scanWalletTopup)
}

// CountTopupsByUser returns how many wallet top-ups userID has.
func (r *WalletRepository) CountTopupsByUser(ctx context.Context, userID uuid.UUID) (int, error) {
	var total int
	err := r.queryRowContext(ctx, `SELECT count(*) FROM wallet_topups WHERE user_id = $1`, userID).Scan(&total)
	return total, err
}

// ExpireStaleTopups marks pending wallet top-ups older than a day expired;
// BorderPay expires its QRIS in an hour, so these were never paid.
func (r *WalletRepository) ExpireStaleTopups(ctx context.Context) (int64, error) {
	res, err := r.execContext(ctx, `
		UPDATE wallet_topups SET status = $1
		WHERE status = $2 AND created_at < now() - interval '24 hours'`,
		models.TopupStatusExpired, models.TopupStatusPending,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
