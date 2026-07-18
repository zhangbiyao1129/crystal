package order

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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

func RunSQLExpiryOnce(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT ir.id, ir.order_id, ir.stone_id, ir.quantity
		FROM inventory_reservations ir
		JOIN orders o ON o.id = ir.order_id
		WHERE ir.status = 'active'
		  AND ir.expires_at <= now()
		  AND o.status = 'pending_payment'
		  AND NOT EXISTS (
			SELECT 1
			FROM payment_attempts pa
			WHERE pa.order_id = o.id AND pa.status = 'failed'
		  )
		FOR UPDATE OF ir, o SKIP LOCKED
	`)
	if err != nil {
		return 0, err
	}
	type expiredReservation struct {
		id       int64
		orderID  int64
		stoneID  int64
		quantity int
	}
	expired := make([]expiredReservation, 0)
	for rows.Next() {
		var item expiredReservation
		if err := rows.Scan(&item.id, &item.orderID, &item.stoneID, &item.quantity); err != nil {
			rows.Close()
			return 0, err
		}
		expired = append(expired, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	for _, item := range expired {
		tag, err := tx.Exec(ctx, `
			UPDATE inventory
			SET reserved = reserved - $2, version = version + 1
			WHERE stone_id = $1 AND reserved >= $2
		`, item.stoneID, item.quantity)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() != 1 {
			return 0, ErrInventoryUnavailable
		}
		tag, err = tx.Exec(ctx, `
			UPDATE inventory_reservations
			SET status = 'expired', released_at = now()
			WHERE id = $1 AND status = 'active'
		`, item.id)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() != 1 {
			return 0, ErrInventoryUnavailable
		}
		if _, err := tx.Exec(ctx, `
			UPDATE orders
			SET status = 'cancelled', updated_at = now()
			WHERE id = $1 AND status = 'pending_payment'
		`, item.orderID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(expired), nil
}

func RunSQLExpiryLoop(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) error {
	if interval <= 0 {
		interval = time.Minute
	}
	if _, err := RunSQLExpiryOnce(ctx, pool); err != nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if _, err := RunSQLExpiryOnce(ctx, pool); err != nil {
				return err
			}
		}
	}
}
