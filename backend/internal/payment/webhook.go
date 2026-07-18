package payment

import (
	"errors"
	"sync"
)

var ErrUnknownOrder = errors.New("unknown order")

const (
	OrderPendingPayment = "pending_payment"
	OrderPaid           = "paid"
	OrderCancelled      = "cancelled"
)

type EventType string

const (
	EventSucceeded EventType = "payment_intent.succeeded"
	EventFailed    EventType = "payment_intent.payment_failed"
	EventCanceled  EventType = "payment_intent.canceled"
)

type PaymentStatus string

const (
	PaymentCreated              PaymentStatus = "created"
	PaymentSucceeded            PaymentStatus = "succeeded"
	PaymentFailed               PaymentStatus = "failed"
	PaymentCanceled             PaymentStatus = "canceled"
	PaymentSucceededAfterCancel PaymentStatus = "succeeded_after_cancellation"
)

type Event struct {
	ID              string
	Type            EventType
	OrderID         string
	PaymentIntentID string
}

type OrderState struct {
	Status        string
	PaymentStatus PaymentStatus
	Reserved      int
	Consumed      int
	ReleaseCount  int
	RefundQueued  bool
}

type WebhookService struct {
	mu                  sync.Mutex
	orders              map[string]*OrderState
	paymentToOrder      map[string]string
	processedEvents     map[string]struct{}
	failNextTransaction bool
}

func NewWebhookService() *WebhookService {
	return &WebhookService{
		orders:          make(map[string]*OrderState),
		paymentToOrder:  make(map[string]string),
		processedEvents: make(map[string]struct{}),
	}
}

func (s *WebhookService) RegisterOrder(orderID, paymentIntentID string, reserved int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[orderID] = &OrderState{
		Status:        OrderPendingPayment,
		PaymentStatus: PaymentCreated,
		Reserved:      reserved,
	}
	s.paymentToOrder[paymentIntentID] = orderID
}

func (s *WebhookService) FailNextTransaction() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNextTransaction = true
}

func (s *WebhookService) Handle(event Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNextTransaction {
		s.failNextTransaction = false
		return errors.New("webhook transaction failed")
	}
	if _, exists := s.processedEvents[event.ID]; exists {
		return nil
	}
	state, ok := s.orders[event.OrderID]
	if !ok {
		return ErrUnknownOrder
	}
	if mappedOrder, ok := s.paymentToOrder[event.PaymentIntentID]; !ok || mappedOrder != event.OrderID {
		return ErrUnknownOrder
	}

	switch event.Type {
	case EventSucceeded:
		s.handleSucceeded(state)
	case EventFailed:
		if state.Status == OrderPendingPayment {
			state.PaymentStatus = PaymentFailed
		}
	case EventCanceled:
		if state.Status == OrderPendingPayment {
			state.PaymentStatus = PaymentCanceled
			state.Status = OrderCancelled
			state.ReleaseCount++
			state.Reserved = 0
		}
	default:
		return errors.New("unsupported webhook event")
	}
	s.processedEvents[event.ID] = struct{}{}
	return nil
}

func (s *WebhookService) handleSucceeded(state *OrderState) {
	switch state.Status {
	case OrderPendingPayment:
		state.PaymentStatus = PaymentSucceeded
		state.Status = OrderPaid
		if state.Reserved > 0 {
			state.Consumed += state.Reserved
			state.Reserved = 0
		}
	case OrderCancelled:
		state.PaymentStatus = PaymentSucceededAfterCancel
		state.RefundQueued = true
	case OrderPaid, "in_production", "shipped", "delivered", "refunded":
		// The event is recorded but has no second side effect.
	}
}

func (s *WebhookService) OrderState(orderID string) OrderState {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.orders[orderID]
	if state == nil {
		return OrderState{}
	}
	return *state
}

func (s *WebhookService) EventCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.processedEvents)
}
