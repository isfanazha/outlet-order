package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"outlet-order/config"
	"outlet-order/models"
	"outlet-order/partner"
	"outlet-order/provider"
	"outlet-order/store"
)

var (
	ErrInvalid       = errors.New("invalid request")
	ErrOrderState    = errors.New("order status not allowed")
	ErrPaymentExists = errors.New("payment already exists")
	ErrSignature     = errors.New("invalid signature")
	ErrAmount        = errors.New("amount mismatch")
)

type Service struct {
	Cfg     config.Config
	Store   *store.Store
	Pay     provider.Client
	Partner partner.Client
	Now     func() time.Time
}

func New(cfg config.Config, st *store.Store, pay provider.Client, pt partner.Client) *Service {
	return &Service{Cfg: cfg, Store: st, Pay: pay, Partner: pt, Now: time.Now}
}

func (s *Service) event(ctx context.Context, orderID int64, name, detail string) {
	err := s.Store.AddEvent(ctx, models.OrderEvent{OrderID: orderID, Name: name, Detail: detail, CreatedAt: s.Now()})
	if err != nil {
		slog.Error("error when AddEvent", "order_id", orderID, "event", name, "err", err)
	}
}
