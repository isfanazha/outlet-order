package models

import "time"

// order status
const (
	StatusDraft      = 0
	StatusWaiting    = 1
	StatusPaid       = 2
	StatusDispatched = 3
	StatusDone       = 4
	StatusExpired    = 8
	StatusCancelled  = 9
)

const (
	PayPending = "PENDING"
	PayPaid    = "PAID"
	PayFailed  = "FAILED"
	PayExpired = "EXPIRED"
)

const (
	MethodQris = "QRIS"
	MethodEDC  = "EDC"
)

type Order struct {
	ID          int64
	Code        string
	OutletCode  string
	CustName    string
	Phone       string
	Destination string
	DistanceKm  int64
	Fleet       string
	Fare        int64
	AdminFee    int64
	Total       int64
	Status      int
	PayMethod   string
	BookingCode string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ExpiredAt   time.Time
	PaidAt      time.Time
}

type Payment struct {
	ID        int64
	OrderID   int64
	Ref       string
	Method    string
	Amount    int64
	Status    string
	QrString  string
	Note      string
	CreatedAt time.Time
	UpdatedAt time.Time
	PaidAt    time.Time
}

type OrderEvent struct {
	OrderID   int64
	Name      string
	Detail    string
	CreatedAt time.Time
}

type DailyReport struct {
	Outlet  string           `json:"outlet"`
	Date    string           `json:"date"`
	Orders  int64            `json:"orders"`
	Revenue int64            `json:"revenue"`
	Fee     int64            `json:"admin_fee"`
	Method  map[string]int64 `json:"by_method"`
}

func StatusText(s int) string {
	switch s {
	case 0:
		return "draft"
	case 1:
		return "waiting_payment"
	case 2:
		return "paid"
	case 3:
		return "dispatched"
	case 4:
		return "completed"
	case 8:
		return "expired"
	case 9:
		return "cancelled"
	}
	return "unknown"
}
