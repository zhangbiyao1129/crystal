package order

import (
	"context"
	"sync"
	"time"
)

const (
	ReservationConsumed ReservationStatus = "consumed"
	ReservationReleased ReservationStatus = "released"
	ReservationExpired  ReservationStatus = "expired"
)

type ReservationRecord struct {
	OrderID   string
	StoneID   int64
	Quantity  int
	ExpiresAt time.Time
	Status    ReservationStatus
	Reserved  int
}

type expiryOrder struct {
	status  OrderStatus
	records map[int64]*ReservationRecord
}

type ExpiryService struct {
	mu     sync.Mutex
	now    func() time.Time
	orders map[string]*expiryOrder
}

func NewExpiryService(now func() time.Time) *ExpiryService {
	if now == nil {
		now = time.Now
	}
	return &ExpiryService{now: now, orders: make(map[string]*expiryOrder)}
}

func (s *ExpiryService) RegisterPendingOrder(orderID string, reserved int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[orderID] = &expiryOrder{
		status:  OrderPendingPayment,
		records: make(map[int64]*ReservationRecord),
	}
	_ = reserved
}

func (s *ExpiryService) RegisterReservation(record ReservationRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[record.OrderID]
	if order == nil {
		order = &expiryOrder{status: OrderPendingPayment, records: make(map[int64]*ReservationRecord)}
		s.orders[record.OrderID] = order
	}
	if record.Status == "" {
		record.Status = ReservationActive
	}
	if record.Reserved == 0 {
		record.Reserved = record.Quantity
	}
	order.records[record.StoneID] = &record
}

func (s *ExpiryService) MarkPaid(orderID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if order := s.orders[orderID]; order != nil {
		if order.status != OrderPendingPayment {
			return
		}
		order.status = OrderPaid
		for _, record := range order.records {
			if record.Status == ReservationActive {
				record.Status = ReservationConsumed
				record.Reserved = 0
			}
		}
	}
}

func (s *ExpiryService) RunExpiryOnce(_ context.Context) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	released := 0
	now := s.now()
	for _, order := range s.orders {
		if order.status != OrderPendingPayment {
			continue
		}
		orderReleased := false
		for _, record := range order.records {
			if record.Status != ReservationActive || now.Before(record.ExpiresAt) {
				continue
			}
			record.Status = ReservationExpired
			record.Reserved = 0
			released++
			orderReleased = true
		}
		if orderReleased {
			order.status = OrderCancelled
		}
	}
	return released
}

func (s *ExpiryService) State(orderID string, stoneID int64) ReservationRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[orderID]
	if order == nil || order.records[stoneID] == nil {
		return ReservationRecord{}
	}
	return *order.records[stoneID]
}

func (s *ExpiryService) OrderStatus(orderID string) OrderStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if order := s.orders[orderID]; order != nil {
		return order.status
	}
	return ""
}

type ExpiryWorker struct {
	service  *ExpiryService
	interval time.Duration
}

func NewExpiryWorker(service *ExpiryService, interval time.Duration) *ExpiryWorker {
	if interval <= 0 {
		interval = time.Minute
	}
	return &ExpiryWorker{service: service, interval: interval}
}

func (w *ExpiryWorker) Interval() time.Duration {
	return w.interval
}

func (w *ExpiryWorker) Run(ctx context.Context) error {
	if w.service == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	w.service.RunExpiryOnce(ctx)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			w.service.RunExpiryOnce(ctx)
		}
	}
}
