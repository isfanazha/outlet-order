package usecase

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"outlet-order/config"
	"outlet-order/models"
	"outlet-order/partner"
	"outlet-order/provider"
	"outlet-order/store"
	"outlet-order/util"
)

type env struct {
	*Service
	sim  *provider.Sim
	taxi *partner.Sim
	now  time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Config{
		CallbackSecret: "test", ProviderTimeout: time.Second,
		OrderTTL: 15 * time.Minute, QrisTTL: 5 * time.Minute,
	}
	e := &env{
		sim:  provider.NewSim(0, "", "test"),
		taxi: &partner.Sim{},
		now:  time.Date(2026, 3, 10, 10, 0, 0, 0, util.WIB),
	}
	e.Service = New(cfg, st, e.sim, e.taxi)
	e.Now = func() time.Time { return e.now }
	return e
}

func (e *env) order(t *testing.T) *models.Order {
	t.Helper()
	o, err := e.CreateOrder(context.Background(), CreateOrderReq{
		OutletCode: "out1", Name: "Budi", Phone: "0812-3456-7890", Destination: "Blok M", DistanceKm: 30, Fleet: "regular",
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func (e *env) pay(t *testing.T, code, method string) *models.Payment {
	t.Helper()
	p, err := e.CreatePayment(context.Background(), code, method)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func success(p *models.Payment) provider.Callback {
	cb := provider.Callback{Ref: p.Ref, Status: "SUCCESS", Amount: p.Amount}
	cb.Signature = provider.Sign("test", cb)
	return cb
}

func TestCreateOrder(t *testing.T) {
	e := setup(t)
	o := e.order(t)
	if o.Code != "OUT1-20260310-0001" || o.Fare != 204000 || o.Phone != "6281234567890" {
		t.Fatalf("unexpected order %+v", o)
	}
	if _, err := e.CreateOrder(context.Background(), CreateOrderReq{OutletCode: "out1"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}

func TestCalcFare(t *testing.T) {
	day := time.Date(2026, 3, 10, 10, 0, 0, 0, util.WIB)
	night := time.Date(2026, 3, 10, 23, 30, 0, 0, util.WIB)
	for _, c := range []struct {
		fleet string
		km    int64
		at    time.Time
		want  int64
	}{
		{"REGULAR", 1, day, 50000},
		{"REGULAR", 30, day, 204000},
		{"REGULAR", 30, night, 245000},
		{"PREMIUM", 10, day, 143000},
	} {
		if got, _ := calcFare(c.fleet, c.km, c.at); got != c.want {
			t.Errorf("%s %dkm: got %d want %d", c.fleet, c.km, got, c.want)
		}
	}
}

func TestPaymentQris(t *testing.T) {
	e, ctx := setup(t), context.Background()
	o := e.order(t)
	p := e.pay(t, o.Code, "QRIS")
	if p.QrString == "" || p.Amount != o.Fare {
		t.Fatalf("unexpected payment %+v", p)
	}
	if err := e.HandleCallback(ctx, success(p)); err != nil {
		t.Fatal(err)
	}
	got, gp, _ := e.GetOrder(ctx, o.Code)
	if got.Status != models.StatusDispatched || got.BookingCode == "" || gp.Status != models.PayPaid {
		t.Fatalf("order %+v payment %+v", got, gp)
	}
}

func TestPaymentEdcFee(t *testing.T) {
	e := setup(t)
	o := e.order(t)
	if p := e.pay(t, o.Code, "EDC"); p.Amount != o.Fare+2500 {
		t.Fatalf("got %d", p.Amount)
	}
}

func TestPaymentOtherMethodRejected(t *testing.T) {
	e := setup(t)
	o := e.order(t)
	e.pay(t, o.Code, "QRIS")
	if _, err := e.CreatePayment(context.Background(), o.Code, "EDC"); !errors.Is(err, ErrPaymentExists) {
		t.Fatalf("got %v", err)
	}
}

func TestCallbackRepeated(t *testing.T) {
	e, ctx := setup(t), context.Background()
	p := e.pay(t, e.order(t).Code, "QRIS")
	for i := 0; i < 3; i++ {
		if err := e.HandleCallback(ctx, success(p)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(e.taxi.Bookings()); n != 1 {
		t.Fatalf("got %d bookings", n)
	}
}

func TestCallbackInvalid(t *testing.T) {
	e, ctx := setup(t), context.Background()
	p := e.pay(t, e.order(t).Code, "QRIS")
	cb := success(p)
	cb.Signature = "x"
	if err := e.HandleCallback(ctx, cb); !errors.Is(err, ErrSignature) {
		t.Fatalf("got %v", err)
	}
	p.Amount++
	if err := e.HandleCallback(ctx, success(p)); !errors.Is(err, ErrAmount) {
		t.Fatalf("got %v", err)
	}
}

func TestPollExpiresQris(t *testing.T) {
	e, ctx := setup(t), context.Background()
	o := e.order(t)
	e.pay(t, o.Code, "QRIS")
	e.now = e.now.Add(6 * time.Minute)
	if err := e.PollPayments(ctx); err != nil {
		t.Fatal(err)
	}
	if _, p, _ := e.GetOrder(ctx, o.Code); p.Status != models.PayExpired {
		t.Fatalf("got %s", p.Status)
	}
	if p := e.pay(t, o.Code, "EDC"); p.Method != "EDC" || p.Status != models.PayPending {
		t.Fatalf("got %+v", p)
	}
}

func TestExpireOrders(t *testing.T) {
	e, ctx := setup(t), context.Background()
	o := e.order(t)
	e.now = e.now.Add(16 * time.Minute)
	if err := e.ExpireOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := e.GetOrder(ctx, o.Code); got.Status != models.StatusExpired {
		t.Fatalf("got %d", got.Status)
	}
}

func TestCancelOrder(t *testing.T) {
	e, ctx := setup(t), context.Background()
	o := e.order(t)
	p := e.pay(t, o.Code, "QRIS")
	if err := e.CancelOrder(ctx, o.Code); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.sim.Inquiry(ctx, p.Ref); st != "VOID" {
		t.Fatalf("got %s", st)
	}
}

func TestReceiptAndReport(t *testing.T) {
	e, ctx := setup(t), context.Background()
	o := e.order(t)
	p := e.pay(t, o.Code, "EDC")
	if err := e.HandleCallback(ctx, success(p)); err != nil {
		t.Fatal(err)
	}
	if err := e.CompleteOrder(ctx, o.Code); err != nil {
		t.Fatal(err)
	}
	txt, err := e.Receipt(ctx, o.Code)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{o.Code, "Rp 206.500", "EDC", "6281******890"} {
		if !strings.Contains(txt, want) {
			t.Errorf("receipt missing %q:\n%s", want, txt)
		}
	}
	rep, err := e.DailyReport(ctx, "out1", "2026-03-10")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Orders != 1 || rep.Revenue != 206500 || rep.Fee != 2500 {
		t.Fatalf("got %+v", rep)
	}
}
