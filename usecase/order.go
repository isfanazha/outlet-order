package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"outlet-order/models"
	"outlet-order/store"
	"outlet-order/util"
)

type CreateOrderReq struct {
	OutletCode  string `json:"outlet_code"`
	Name        string `json:"name"`
	Phone       string `json:"phone"`
	Destination string `json:"destination"`
	DistanceKm  int64  `json:"distance_km"`
	Fleet       string `json:"fleet"`
}

func (s *Service) CreateOrder(ctx context.Context, req CreateOrderReq) (*models.Order, error) {
	if req.OutletCode == "" || req.Name == "" || req.Destination == "" || req.DistanceKm <= 0 {
		return nil, ErrInvalid
	}
	now := s.Now()
	fleet := strings.ToUpper(req.Fleet)
	fare, ok := calcFare(fleet, req.DistanceKm, now)
	if !ok {
		return nil, fmt.Errorf("%w: unknown fleet %q", ErrInvalid, req.Fleet)
	}

	day := now.In(util.WIB).Format("20060102")
	seq, err := s.Store.NextSeq(ctx, req.OutletCode+"-"+day)
	if err != nil {
		return nil, err
	}
	o := &models.Order{
		Code:        fmt.Sprintf("%s-%s-%04d", strings.ToUpper(req.OutletCode), day, seq),
		OutletCode:  strings.ToUpper(req.OutletCode),
		CustName:    req.Name,
		Phone:       util.NormalizePhone(req.Phone),
		Destination: req.Destination,
		DistanceKm:  req.DistanceKm,
		Fleet:       fleet,
		Fare:        fare,
		Total:       fare,
		Status:      models.StatusWaiting,
		CreatedAt:   now,
		UpdatedAt:   now,
		ExpiredAt:   now.Add(s.Cfg.OrderTTL),
	}
	if err := s.Store.InsertOrder(ctx, o); err != nil {
		return nil, err
	}
	s.event(ctx, o.ID, "created", o.Fleet)
	return o, nil
}

func (s *Service) GetOrder(ctx context.Context, code string) (*models.Order, *models.Payment, error) {
	o, err := s.Store.GetOrderByCode(ctx, code)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.Store.GetPaymentByOrder(ctx, o.ID)
	if errors.Is(err, store.ErrNotFound) {
		return o, nil, nil
	}
	return o, p, err
}

func (s *Service) CancelOrder(ctx context.Context, code string) error {
	o, p, err := s.GetOrder(ctx, code)
	if err != nil {
		return err
	}
	if o.Status != models.StatusWaiting {
		return ErrOrderState
	}
	if p != nil && p.Status == models.PayPending {
		if err := s.Pay.Void(ctx, p.Ref); err != nil {
			slog.Warn("error when Void", "ref", p.Ref, "err", err)
		}
	}
	o.Status = models.StatusCancelled
	o.UpdatedAt = s.Now()
	if err := s.Store.SaveOrder(ctx, o); err != nil {
		return err
	}
	s.event(ctx, o.ID, "cancelled", "")
	return nil
}

// dipanggil sistem armada kalau perjalanan selesai
func (s *Service) CompleteOrder(ctx context.Context, code string) error {
	o, err := s.Store.GetOrderByCode(ctx, code)
	if err != nil {
		return err
	}
	if o.Status == 4 {
		return nil
	}
	if o.Status != 3 {
		return ErrOrderState
	}
	o.Status = 4
	o.UpdatedAt = s.Now()
	if err := s.Store.SaveOrder(ctx, o); err != nil {
		return err
	}
	s.event(ctx, o.ID, "completed", "")
	return nil
}
