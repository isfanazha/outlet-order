package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type simTrx struct {
	method   string
	amount   int64
	status   string
	refunded int64
}

// Sim pengganti payment provider untuk lokal
type Sim struct {
	Latency     time.Duration
	CallbackURL string
	Secret      string

	mu  sync.Mutex
	trx map[string]*simTrx
}

func NewSim(latency time.Duration, callbackURL, secret string) *Sim {
	return &Sim{Latency: latency, CallbackURL: callbackURL, Secret: secret, trx: map[string]*simTrx{}}
}

func (s *Sim) wait(ctx context.Context) error {
	select {
	case <-time.After(s.Latency):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Sim) Charge(ctx context.Context, req ChargeRequest) (*ChargeResult, error) {
	s.mu.Lock()
	if _, ok := s.trx[req.Ref]; !ok {
		s.trx[req.Ref] = &simTrx{method: req.Method, amount: req.Amount, status: "PENDING"}
	}
	s.mu.Unlock()

	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	res := &ChargeResult{Ref: req.Ref}
	if req.Method == "QRIS" {
		res.QrString = fmt.Sprintf("00020101SIM%s%d", req.Ref, req.Amount)
	}
	return res, nil
}

func (s *Sim) Inquiry(ctx context.Context, ref string) (string, error) {
	if err := s.wait(ctx); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.trx[ref]
	if !ok {
		return "", ErrRefNotFound
	}
	return t.status, nil
}

func (s *Sim) Void(ctx context.Context, ref string) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.trx[ref]
	if !ok {
		return ErrRefNotFound
	}
	if t.status == "SUCCESS" {
		return ErrAlreadyPaid
	}
	t.status = "VOID"
	return nil
}

func (s *Sim) Refund(ctx context.Context, ref string, amount int64) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.trx[ref]
	if !ok {
		return ErrRefNotFound
	}
	if t.status != "SUCCESS" || t.refunded+amount > t.amount {
		return ErrNotPayable
	}
	t.refunded += amount
	return nil
}

// Pay = customer menyelesaikan pembayaran di sisi provider
func (s *Sim) Pay(ref string) error {
	s.mu.Lock()
	t, ok := s.trx[ref]
	if !ok {
		s.mu.Unlock()
		return ErrRefNotFound
	}
	if t.status != "PENDING" {
		s.mu.Unlock()
		return ErrNotPayable
	}
	t.status = "SUCCESS"
	cb := Callback{Ref: ref, Status: "SUCCESS", Amount: t.amount}
	s.mu.Unlock()

	cb.Signature = Sign(s.Secret, cb)
	return s.send(cb)
}

func (s *Sim) send(cb Callback) error {
	b, err := json.Marshal(cb)
	if err != nil {
		return err
	}
	resp, err := http.Post(s.CallbackURL, "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("callback got %d", resp.StatusCode)
	}
	return nil
}
