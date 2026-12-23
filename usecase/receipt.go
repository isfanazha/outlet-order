package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"outlet-order/models"
	"outlet-order/util"
)

func (s *Service) Receipt(ctx context.Context, code string) (string, error) {
	o, p, err := s.GetOrder(ctx, code)
	if err != nil {
		return "", err
	}
	if o.Status < 2 || o.Status > 4 || p == nil {
		return "", ErrOrderState
	}

	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "%-14s%s\n", k, v) }
	b.WriteString("STRUK PEMBAYARAN\n")
	line("Order", o.Code)
	line("Waktu", o.PaidAt.In(util.WIB).Format("02/01/2006 15:04"))
	line("Nama", o.CustName)
	line("Telepon", util.MaskPhone(o.Phone))
	line("Tujuan", o.Destination)
	line("Armada", o.Fleet)
	line("Booking", o.BookingCode)
	line("Tarif", util.Rupiah(o.Fare))
	if o.AdminFee > 0 {
		line("Biaya admin", util.Rupiah(o.AdminFee))
	}
	line("Total", util.Rupiah(p.Amount))
	line("Bayar via", o.PayMethod)
	line("Ref", p.Ref)
	return b.String(), nil
}

func (s *Service) DailyReport(ctx context.Context, outlet, date string) (*models.DailyReport, error) {
	from, err := time.ParseInLocation("2006-01-02", date, util.WIB)
	if err != nil || outlet == "" {
		return nil, ErrInvalid
	}
	return s.Store.DailyReport(ctx, strings.ToUpper(outlet), from, from.AddDate(0, 0, 1))
}
