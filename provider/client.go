package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

var (
	ErrRefNotFound = errors.New("provider: ref not found")
	ErrAlreadyPaid = errors.New("provider: already paid")
	ErrNotPayable  = errors.New("provider: transaction not payable")
)

type ChargeRequest struct {
	Ref    string
	Method string
	Amount int64
}

type ChargeResult struct {
	Ref      string
	QrString string
}

type Callback struct {
	Ref       string `json:"ref"`
	Status    string `json:"status"` // SUCCESS | FAILED
	Amount    int64  `json:"amount"`
	Signature string `json:"signature"`
}

type Client interface {
	Charge(ctx context.Context, req ChargeRequest) (*ChargeResult, error)
	// Inquiry mengembalikan PENDING, SUCCESS, FAILED atau VOID
	Inquiry(ctx context.Context, ref string) (string, error)
	Void(ctx context.Context, ref string) error
	// belum dipakai, refund masih manual lewat finance
	Refund(ctx context.Context, ref string, amount int64) error
}

func Sign(secret string, cb Callback) string {
	m := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(m, "%s|%s|%d", cb.Ref, cb.Status, cb.Amount)
	return hex.EncodeToString(m.Sum(nil))
}

func Verify(secret string, cb Callback) bool {
	return hmac.Equal([]byte(Sign(secret, cb)), []byte(cb.Signature))
}
