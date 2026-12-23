package usecase

import (
	"context"
	"log/slog"
	"time"

	"outlet-order/models"
	"outlet-order/partner"
)

const batchSize = 100

func (s *Service) RunWorkers(ctx context.Context) {
	go loop(ctx, s.Cfg.PollInterval, s.PollPayments)
	go loop(ctx, s.Cfg.ExpiryInterval, s.ExpireOrders)
	go loop(ctx, s.Cfg.ExpiryInterval, s.RetryDispatch)
}

func loop(ctx context.Context, every time.Duration, fn func(context.Context) error) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := fn(ctx); err != nil {
				slog.Error("worker error", "err", err)
			}
		}
	}
}

// PollPayments jaga-jaga kalau callback tidak sampai
func (s *Service) PollPayments(ctx context.Context) error {
	list, err := s.Store.ListPendingPayments(ctx, batchSize)
	if err != nil {
		return err
	}
	for _, p := range list {
		if err := s.checkPayment(ctx, p); err != nil {
			slog.Error("error when checkPayment", "ref", p.Ref, "err", err)
		}
	}
	return nil
}

func (s *Service) checkPayment(ctx context.Context, p *models.Payment) error {
	cctx, cancel := context.WithTimeout(ctx, s.Cfg.ProviderTimeout)
	defer cancel()

	status, err := s.Pay.Inquiry(cctx, p.Ref)
	if err != nil {
		p.Status = models.PayFailed
		p.Note = err.Error()
		p.UpdatedAt = s.Now()
		return s.Store.SavePayment(ctx, p)
	}

	switch status {
	case "SUCCESS":
		if err := s.settleOrder(ctx, p); err != nil {
			return err
		}
		p.Status = models.PayPaid
		p.PaidAt = s.Now()
	case "FAILED", "VOID":
		p.Status = models.PayFailed
	default:
		if p.Method != models.MethodQris || s.Now().Sub(p.CreatedAt) < s.Cfg.QrisTTL {
			return nil
		}
		p.Status = models.PayExpired
	}
	p.UpdatedAt = s.Now()
	return s.Store.SavePayment(ctx, p)
}

func (s *Service) ExpireOrders(ctx context.Context) error {
	list, err := s.Store.ListExpiredOrders(ctx, s.Now(), batchSize)
	if err != nil {
		return err
	}
	for _, o := range list {
		// TODO: cek payment juga?
		o.Status = 8
		o.UpdatedAt = s.Now()
		if err := s.Store.SaveOrder(ctx, o); err != nil {
			return err
		}
		s.event(ctx, o.ID, "expired", "")
	}
	return nil
}

func (s *Service) RetryDispatch(ctx context.Context) error {
	list, err := s.Store.ListUndispatched(ctx, s.Now().Add(-time.Minute), batchSize)
	if err != nil {
		return err
	}
	for _, o := range list {
		booking, err := s.Partner.Book(ctx, bookRequest(o))
		if err != nil {
			slog.Error("error when Book", "order", o.Code, "err", err)
			continue
		}
		o.Status = 3
		o.BookingCode = booking
		o.UpdatedAt = s.Now()
		if err := s.Store.SaveOrder(ctx, o); err != nil {
			return err
		}
		s.event(ctx, o.ID, "dispatched", booking)
	}
	return nil
}

func bookRequest(o *models.Order) partner.BookRequest {
	return partner.BookRequest{
		OrderCode:   o.Code,
		Fleet:       o.Fleet,
		Destination: o.Destination,
		CustName:    o.CustName,
		Phone:       o.Phone,
	}
}
