package partner

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type BookRequest struct {
	OrderCode   string
	Fleet       string
	Destination string
	CustName    string
	Phone       string
}

type Client interface {
	Book(ctx context.Context, req BookRequest) (string, error)
}

// Sim pengganti sistem armada. Setiap Book mengirim satu taksi.
type Sim struct {
	Delay time.Duration

	mu    sync.Mutex
	n     int
	books []BookRequest
}

func (s *Sim) Book(ctx context.Context, req BookRequest) (string, error) {
	select {
	case <-time.After(s.Delay):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	s.books = append(s.books, req)
	return fmt.Sprintf("BK%06d", s.n), nil
}

func (s *Sim) Bookings() []BookRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]BookRequest(nil), s.books...)
}
