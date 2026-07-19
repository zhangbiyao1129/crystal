package push

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var ErrUnavailable = errors.New("push provider unavailable")

type Status string

const (
	StatusPending Status = "pending"
	StatusOK      Status = "ok"
	StatusError   Status = "error"
)

type Ticket struct {
	ID     string
	Status Status
}

type Receipt struct {
	ID     string
	Status Status
}

type Provider interface {
	Send(context.Context, string, uuid.UUID) (Ticket, error)
	GetReceipt(context.Context, string) (Receipt, error)
}

// ExpoProvider is the integration boundary for Expo push tickets and receipts.
// Network credentials and the concrete HTTP client are injected in the worker.
type ExpoProvider struct{}

func (ExpoProvider) Send(context.Context, string, uuid.UUID) (Ticket, error) {
	return Ticket{}, ErrUnavailable
}

func (ExpoProvider) GetReceipt(context.Context, string) (Receipt, error) {
	return Receipt{}, ErrUnavailable
}
