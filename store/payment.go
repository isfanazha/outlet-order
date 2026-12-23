package store

import (
	"context"
	"database/sql"
	"errors"

	"outlet-order/models"
)

const paymentCols = `id, order_id, ref, method, amount, status, qr_string, note, created_at, updated_at, paid_at`

func scanPayment(r scanner) (*models.Payment, error) {
	var p models.Payment
	var created, updated, paid int64
	err := r.Scan(&p.ID, &p.OrderID, &p.Ref, &p.Method, &p.Amount, &p.Status, &p.QrString, &p.Note, &created, &updated, &paid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.CreatedAt, p.UpdatedAt, p.PaidAt = fromUnix(created), fromUnix(updated), fromUnix(paid)
	return &p, nil
}

func (s *Store) InsertPayment(ctx context.Context, p *models.Payment) error {
	res, err := s.db.ExecContext(ctx, `INSERT INTO payments (order_id, ref, method, amount, status, qr_string, note,
		created_at, updated_at, paid_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		p.OrderID, p.Ref, p.Method, p.Amount, p.Status, p.QrString, p.Note,
		toUnix(p.CreatedAt), toUnix(p.UpdatedAt), toUnix(p.PaidAt))
	if err != nil {
		return err
	}
	p.ID, err = res.LastInsertId()
	return err
}

func (s *Store) GetPaymentByOrder(ctx context.Context, orderID int64) (*models.Payment, error) {
	return scanPayment(s.db.QueryRowContext(ctx, `SELECT `+paymentCols+` FROM payments WHERE order_id = ?`, orderID))
}

func (s *Store) GetPaymentByRef(ctx context.Context, ref string) (*models.Payment, error) {
	return scanPayment(s.db.QueryRowContext(ctx, `SELECT `+paymentCols+` FROM payments WHERE ref = ?`, ref))
}

func (s *Store) SavePayment(ctx context.Context, p *models.Payment) error {
	_, err := s.db.ExecContext(ctx, `UPDATE payments SET ref=?, method=?, amount=?, status=?, qr_string=?, note=?,
		created_at=?, updated_at=?, paid_at=? WHERE id=?`,
		p.Ref, p.Method, p.Amount, p.Status, p.QrString, p.Note,
		toUnix(p.CreatedAt), toUnix(p.UpdatedAt), toUnix(p.PaidAt), p.ID)
	return err
}

func (s *Store) ListPendingPayments(ctx context.Context, limit int) ([]*models.Payment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+paymentCols+` FROM payments WHERE status = 'PENDING' ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
