package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"outlet-order/models"
	"outlet-order/provider"
	"outlet-order/util"
)

func (s *Service) CreatePayment(ctx context.Context, code, method string) (*models.Payment, error) {
	if method != models.MethodQris && method != models.MethodEDC {
		return nil, fmt.Errorf("%w: unknown method %q", ErrInvalid, method)
	}
	o, p, err := s.GetOrder(ctx, code)
	if err != nil {
		return nil, err
	}
	if o.Status != models.StatusWaiting {
		return nil, ErrOrderState
	}
	if p != nil && p.Status == models.PayPending {
		if p.Method != method {
			return nil, ErrPaymentExists
		}
		return p, nil
	}
	if p != nil && p.Status == models.PayPaid {
		return nil, ErrPaymentExists
	}

	now := s.Now()
	o.PayMethod = method
	o.AdminFee = adminFee(method)
	o.Total = o.Fare + o.AdminFee
	o.UpdatedAt = now
	if err := s.Store.SaveOrder(ctx, o); err != nil {
		return nil, err
	}

	if p == nil {
		p = &models.Payment{OrderID: o.ID}
	}
	p.Ref = util.NewRef(method[:2])
	p.Method = method
	p.Amount = o.Total
	p.Status = models.PayPending
	p.QrString = ""
	p.Note = ""
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.ID == 0 {
		err = s.Store.InsertPayment(ctx, p)
	} else {
		err = s.Store.SavePayment(ctx, p)
	}
	if err != nil {
		return nil, err
	}

	cctx, cancel := context.WithTimeout(ctx, s.Cfg.ProviderTimeout)
	defer cancel()
	res, err := s.Pay.Charge(cctx, provider.ChargeRequest{Ref: p.Ref, Method: method, Amount: p.Amount})
	if err != nil {
		slog.Error("error when Charge", "ref", p.Ref, "err", err)
		p.Status = models.PayFailed
		p.Note = err.Error()
		p.UpdatedAt = s.Now()
		if e := s.Store.SavePayment(ctx, p); e != nil {
			slog.Error("error when SavePayment", "ref", p.Ref, "err", e)
		}
		return nil, fmt.Errorf("charge: %w", err)
	}

	p.QrString = res.QrString
	p.UpdatedAt = s.Now()
	if err := s.Store.SavePayment(ctx, p); err != nil {
		return nil, err
	}
	s.event(ctx, o.ID, "payment_created", method+" "+p.Ref)
	return p, nil
}

func (s *Service) HandleCallback(ctx context.Context, cb provider.Callback) error {
	if !provider.Verify(s.Cfg.CallbackSecret, cb) {
		return ErrSignature
	}
	p, err := s.Store.GetPaymentByRef(ctx, cb.Ref)
	if err != nil {
		return err
	}
	if p.Status == models.PayPaid {
		return nil
	}
	if p.Amount != cb.Amount {
		return ErrAmount
	}

	switch cb.Status {
	case "SUCCESS":
		// order dulu, kalau gagal provider akan kirim ulang callback
		if err := s.settleOrder(ctx, p); err != nil {
			return err
		}
		p.Status = models.PayPaid
		p.PaidAt = s.Now()
	case "FAILED":
		p.Status = models.PayFailed
		p.Note = "failed by provider"
	default:
		return ErrInvalid
	}
	p.UpdatedAt = s.Now()
	return s.Store.SavePayment(ctx, p)
}

func (s *Service) settleOrder(ctx context.Context, p *models.Payment) error {
	o, err := s.Store.GetOrder(ctx, p.OrderID)
	if err != nil {
		return err
	}
	if o.Status >= 2 {
		// sudah diproses
		return nil
	}
	now := s.Now()
	o.PaidAt = now
	o.UpdatedAt = now

	booking, err := s.Partner.Book(ctx, bookRequest(o))
	if err != nil {
		// nanti dicoba lagi oleh RetryDispatch
		slog.Error("error when Book", "order", o.Code, "err", err)
		o.Status = models.StatusPaid
	} else {
		o.Status = models.StatusDispatched
		o.BookingCode = booking
	}
	if err := s.Store.SaveOrder(ctx, o); err != nil {
		return err
	}
	s.event(ctx, o.ID, "paid", p.Method+" "+p.Ref)
	return nil
}
