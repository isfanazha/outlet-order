package transport

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"outlet-order/models"
	"outlet-order/provider"
	"outlet-order/store"
	"outlet-order/usecase"
)

type Handler struct {
	Svc *usecase.Service
	Sim *provider.Sim
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /orders", h.createOrder)
	mux.HandleFunc("GET /orders/{code}", h.getOrder)
	mux.HandleFunc("POST /orders/{code}/payments", h.createPayment)
	mux.HandleFunc("POST /orders/{code}/cancel", h.cancelOrder)
	mux.HandleFunc("POST /orders/{code}/complete", h.completeOrder)
	mux.HandleFunc("GET /orders/{code}/receipt", h.receipt)
	mux.HandleFunc("POST /payments/callback", h.callback)
	mux.HandleFunc("GET /reports/daily", h.report)
	if h.Sim != nil {
		mux.HandleFunc("POST /sim/pay/{ref}", h.simPay)
	}
	return logging(mux)
}

type paymentResp struct {
	Ref      string `json:"ref"`
	Method   string `json:"method"`
	Amount   int64  `json:"amount"`
	Status   string `json:"status"`
	QrString string `json:"qr_string,omitempty"`
}

type orderResp struct {
	Code        string       `json:"code"`
	Status      string       `json:"status"`
	Fare        int64        `json:"fare"`
	AdminFee    int64        `json:"admin_fee"`
	Total       int64        `json:"total"`
	BookingCode string       `json:"booking_code,omitempty"`
	ExpiredAt   time.Time    `json:"expired_at"`
	Payment     *paymentResp `json:"payment,omitempty"`
}

func toPayment(p *models.Payment) *paymentResp {
	if p == nil {
		return nil
	}
	return &paymentResp{Ref: p.Ref, Method: p.Method, Amount: p.Amount, Status: p.Status, QrString: p.QrString}
}

func toOrder(o *models.Order, p *models.Payment) orderResp {
	return orderResp{
		Code: o.Code, Status: models.StatusText(o.Status), Fare: o.Fare, AdminFee: o.AdminFee, Total: o.Total,
		BookingCode: o.BookingCode, ExpiredAt: o.ExpiredAt, Payment: toPayment(p),
	}
}

func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	var req usecase.CreateOrderReq
	if !decode(w, r, &req) {
		return
	}
	o, err := h.Svc.CreateOrder(r.Context(), req)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusCreated, toOrder(o, nil))
}

func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	o, p, err := h.Svc.GetOrder(r.Context(), r.PathValue("code"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, toOrder(o, p))
}

func (h *Handler) createPayment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string `json:"method"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, err := h.Svc.CreatePayment(r.Context(), r.PathValue("code"), strings.ToUpper(req.Method))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusCreated, toPayment(p))
}

func (h *Handler) cancelOrder(w http.ResponseWriter, r *http.Request) {
	done(w, h.Svc.CancelOrder(r.Context(), r.PathValue("code")))
}

func (h *Handler) completeOrder(w http.ResponseWriter, r *http.Request) {
	done(w, h.Svc.CompleteOrder(r.Context(), r.PathValue("code")))
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	var cb provider.Callback
	if !decode(w, r, &cb) {
		return
	}
	done(w, h.Svc.HandleCallback(r.Context(), cb))
}

func (h *Handler) simPay(w http.ResponseWriter, r *http.Request) {
	done(w, h.Sim.Pay(r.PathValue("ref")))
}

func (h *Handler) receipt(w http.ResponseWriter, r *http.Request) {
	txt, err := h.Svc.Receipt(r.Context(), r.PathValue("code"))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(txt))
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	rep, err := h.Svc.DailyReport(r.Context(), r.URL.Query().Get("outlet"), r.URL.Query().Get("date"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, rep)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return false
	}
	return true
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func done(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"status": "ok"})
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, provider.ErrRefNotFound):
		code = http.StatusNotFound
	case errors.Is(err, usecase.ErrInvalid), errors.Is(err, usecase.ErrAmount):
		code = http.StatusBadRequest
	case errors.Is(err, usecase.ErrSignature):
		code = http.StatusUnauthorized
	case errors.Is(err, usecase.ErrOrderState), errors.Is(err, usecase.ErrPaymentExists), errors.Is(err, provider.ErrNotPayable):
		code = http.StatusConflict
	}
	reply(w, code, map[string]string{"error": err.Error()})
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "took", time.Since(start).String())
	})
}
