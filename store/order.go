package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"outlet-order/models"
)

const orderCols = `id, code, outlet_code, cust_name, phone, destination, distance_km, fleet, fare, admin_fee,
	total, status, pay_method, booking_code, created_at, updated_at, expired_at, paid_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanOrder(r scanner) (*models.Order, error) {
	var o models.Order
	var created, updated, expired, paid int64
	err := r.Scan(&o.ID, &o.Code, &o.OutletCode, &o.CustName, &o.Phone, &o.Destination, &o.DistanceKm, &o.Fleet,
		&o.Fare, &o.AdminFee, &o.Total, &o.Status, &o.PayMethod, &o.BookingCode, &created, &updated, &expired, &paid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.CreatedAt, o.UpdatedAt = fromUnix(created), fromUnix(updated)
	o.ExpiredAt, o.PaidAt = fromUnix(expired), fromUnix(paid)
	return &o, nil
}

func (s *Store) InsertOrder(ctx context.Context, o *models.Order) error {
	res, err := s.db.ExecContext(ctx, `INSERT INTO orders (code, outlet_code, cust_name, phone, destination, distance_km,
		fleet, fare, admin_fee, total, status, pay_method, booking_code, created_at, updated_at, expired_at, paid_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		o.Code, o.OutletCode, o.CustName, o.Phone, o.Destination, o.DistanceKm, o.Fleet, o.Fare, o.AdminFee, o.Total,
		o.Status, o.PayMethod, o.BookingCode, toUnix(o.CreatedAt), toUnix(o.UpdatedAt), toUnix(o.ExpiredAt), toUnix(o.PaidAt))
	if err != nil {
		return err
	}
	o.ID, err = res.LastInsertId()
	return err
}

func (s *Store) GetOrder(ctx context.Context, id int64) (*models.Order, error) {
	return scanOrder(s.db.QueryRowContext(ctx, `SELECT `+orderCols+` FROM orders WHERE id = ?`, id))
}

func (s *Store) GetOrderByCode(ctx context.Context, code string) (*models.Order, error) {
	return scanOrder(s.db.QueryRowContext(ctx, `SELECT `+orderCols+` FROM orders WHERE code = ?`, code))
}

func (s *Store) SaveOrder(ctx context.Context, o *models.Order) error {
	_, err := s.db.ExecContext(ctx, `UPDATE orders SET admin_fee=?, total=?, status=?, pay_method=?, booking_code=?,
		updated_at=?, paid_at=? WHERE id=?`,
		o.AdminFee, o.Total, o.Status, o.PayMethod, o.BookingCode, toUnix(o.UpdatedAt), toUnix(o.PaidAt), o.ID)
	return err
}

func (s *Store) ListExpiredOrders(ctx context.Context, now time.Time, limit int) ([]*models.Order, error) {
	return s.listOrders(ctx, `status IN (0, 1) AND expired_at < ? ORDER BY id LIMIT ?`, toUnix(now), limit)
}

// order yang sudah dibayar tapi belum dapat booking
func (s *Store) ListUndispatched(ctx context.Context, before time.Time, limit int) ([]*models.Order, error) {
	return s.listOrders(ctx, `status = 2 AND updated_at < ? ORDER BY id LIMIT ?`, toUnix(before), limit)
}

func (s *Store) listOrders(ctx context.Context, where string, args ...any) ([]*models.Order, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+orderCols+` FROM orders WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) AddEvent(ctx context.Context, e models.OrderEvent) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO order_events (order_id, name, detail, created_at) VALUES (?,?,?,?)`,
		e.OrderID, e.Name, e.Detail, toUnix(e.CreatedAt))
	return err
}

func (s *Store) ListEvents(ctx context.Context, orderID int64) ([]models.OrderEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT order_id, name, detail, created_at FROM order_events WHERE order_id=? ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.OrderEvent
	for rows.Next() {
		var e models.OrderEvent
		var at int64
		if err := rows.Scan(&e.OrderID, &e.Name, &e.Detail, &at); err != nil {
			return nil, err
		}
		e.CreatedAt = fromUnix(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) DailyReport(ctx context.Context, outlet string, from, to time.Time) (*models.DailyReport, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.method, COUNT(1), SUM(p.amount), SUM(o.admin_fee)
		FROM orders o JOIN payments p ON p.order_id = o.id
		WHERE o.outlet_code = ? AND o.status IN (2, 3, 4) AND o.paid_at >= ? AND o.paid_at < ?
		GROUP BY p.method`, outlet, toUnix(from), toUnix(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rep := &models.DailyReport{Outlet: outlet, Date: from.Format("2006-01-02"), Method: map[string]int64{}}
	for rows.Next() {
		var method string
		var n, amount, fee int64
		if err := rows.Scan(&method, &n, &amount, &fee); err != nil {
			return nil, err
		}
		rep.Orders += n
		rep.Revenue += amount
		rep.Fee += fee
		rep.Method[method] = amount
	}
	return rep, rows.Err()
}
