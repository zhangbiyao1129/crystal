package payment

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
)

var ErrUnknownOrder = errors.New("unknown order")

const (
	OrderPendingPayment = "pending_payment"
	OrderPaid           = "paid"
	OrderCancelled      = "cancelled"
)

type EventType string

const (
	EventSucceeded       EventType = "payment_intent.succeeded"
	EventFailed          EventType = "payment_intent.payment_failed"
	EventCanceled        EventType = "payment_intent.canceled"
	EventRefundSucceeded EventType = "refund.succeeded"
	EventRefundFailed    EventType = "refund.failed"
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
	ID                           string
	Type                         EventType
	OrderID                      string
	PaymentIntentID              string
	RefundID                     string
	StripeRefundID               string
	StripeTaxTransactionID       string
	StripeTaxRefundTransactionID string
	RawPayload                   []byte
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

func (s *WebhookService) Process(_ context.Context, event Event) error {
	return s.Handle(event)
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

type SQLWebhookService struct {
	pool *pgxpool.Pool
}

func webhookEventShouldProcess(processedAt *time.Time) bool {
	return processedAt == nil
}

func NewSQLWebhookService(pool *pgxpool.Pool) *SQLWebhookService {
	return &SQLWebhookService{pool: pool}
}

func (s *SQLWebhookService) Process(ctx context.Context, event Event) error {
	payload := event.RawPayload
	if len(payload) == 0 {
		var err error
		payload, err = json.Marshal(event)
		if err != nil {
			return err
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var eventID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO webhook_events (provider, provider_event_id, payload)
		VALUES ('stripe', $1, $2)
		ON CONFLICT (provider, provider_event_id) DO NOTHING
		RETURNING id
	`, event.ID, payload).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		var processedAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT id, processed_at
			FROM webhook_events
			WHERE provider = 'stripe' AND provider_event_id = $1
			FOR UPDATE
		`, event.ID).Scan(&eventID, &processedAt); err != nil {
			return err
		}
		if !webhookEventShouldProcess(processedAt) {
			return nil
		}
		err = nil
	}
	if err != nil {
		return err
	}
	if event.Type == EventRefundSucceeded || event.Type == EventRefundFailed {
		return s.processSQLRefundEvent(ctx, tx, eventID, event)
	}

	var paymentAttemptID, orderID int64
	var orderPublicID uuid.UUID
	var paymentStatus, orderStatus string
	err = tx.QueryRow(ctx, `
		SELECT pa.id, pa.order_id, o.public_id, pa.status::text, o.status::text
		FROM payment_attempts pa
		JOIN orders o ON o.id = pa.order_id
		WHERE pa.stripe_payment_intent_id = $1
		FOR UPDATE OF pa, o
	`, event.PaymentIntentID).Scan(&paymentAttemptID, &orderID, &orderPublicID, &paymentStatus, &orderStatus)
	if err != nil {
		return err
	}

	switch event.Type {
	case EventSucceeded:
		if orderStatus == string(OrderCancelled) {
			if _, err := tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = 'succeeded_after_cancellation', updated_at = now()
				WHERE id = $1
			`, paymentAttemptID); err != nil {
				return err
			}
			if err := notification.EnqueueTx(ctx, tx, "payment.late_success.refund", json.RawMessage(payload)); err != nil {
				return err
			}
			if err := insertPaymentAudit(ctx, tx, "payment.late_success", "order", orderPublicID, map[string]any{
				"status": "succeeded_after_cancellation",
			}); err != nil {
				return err
			}
		} else if orderStatus == string(OrderPendingPayment) {
			if err := consumeSQLReservations(ctx, tx, orderID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = 'succeeded', updated_at = now()
				WHERE id = $1
			`, paymentAttemptID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE orders
				SET status = 'paid',
				    stripe_tax_transaction_id = COALESCE(NULLIF($2, ''), stripe_tax_transaction_id),
				    updated_at = now()
				WHERE id = $1 AND status = 'pending_payment'
			`, orderID, event.StripeTaxTransactionID); err != nil {
				return err
			}
			if err := insertPaymentAuditAndOutbox(ctx, tx, "payment.succeeded", "order", orderPublicID, map[string]any{"status": "paid"}); err != nil {
				return err
			}
		}
	case EventFailed:
		if orderStatus == string(OrderPendingPayment) {
			if _, err := tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = 'failed', updated_at = now()
				WHERE id = $1
			`, paymentAttemptID); err != nil {
				return err
			}
			if err := insertPaymentAuditAndOutbox(ctx, tx, "payment.failed", "order", orderPublicID, map[string]any{"status": "failed"}); err != nil {
				return err
			}
		}
	case EventCanceled:
		if orderStatus == string(OrderPendingPayment) {
			if err := releaseSQLReservations(ctx, tx, orderID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = 'cancelled', updated_at = now()
				WHERE id = $1
			`, paymentAttemptID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE orders
				SET status = 'cancelled', updated_at = now()
				WHERE id = $1 AND status = 'pending_payment'
			`, orderID); err != nil {
				return err
			}
			if err := insertPaymentAuditAndOutbox(ctx, tx, "payment.canceled", "order", orderPublicID, map[string]any{"status": "cancelled"}); err != nil {
				return err
			}
		}
	default:
		return errors.New("unsupported webhook event")
	}

	if _, err := tx.Exec(ctx, `UPDATE webhook_events SET processed_at = now() WHERE id = $1`, eventID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *SQLWebhookService) processSQLRefundEvent(ctx context.Context, tx pgx.Tx, eventID int64, event Event) error {
	var refundInternalID, orderID int64
	var status string
	var restoreInventory bool
	if err := tx.QueryRow(ctx, `
		SELECT r.id, r.order_id, r.status::text, r.restore_inventory
		FROM refunds r
		WHERE r.public_id = $1
		FOR UPDATE
	`, event.RefundID).Scan(&refundInternalID, &orderID, &status, &restoreInventory); err != nil {
		return err
	}
	if event.Type == EventRefundFailed {
		if status == RefundSucceeded || status == RefundFailed {
			// Terminal refund states ignore late or duplicate failure events.
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE refunds
				SET status = 'failed', updated_at = now()
				WHERE id = $1 AND status <> 'succeeded'
			`, refundInternalID); err != nil {
				return err
			}
			refundPublicID, err := uuid.Parse(event.RefundID)
			if err != nil {
				return err
			}
			if err := insertPaymentAuditAndOutbox(ctx, tx, "refund.failed", "refund", refundPublicID, map[string]any{"status": "failed"}); err != nil {
				return err
			}
		}
	} else if status != RefundSucceeded {
		if _, err := tx.Exec(ctx, `
			UPDATE refunds
			SET status = 'succeeded',
			    stripe_refund_id = $2,
			    stripe_tax_refund_transaction_id = COALESCE(NULLIF($3, ''), stripe_tax_refund_transaction_id),
			    updated_at = now()
			WHERE id = $1 AND status <> 'succeeded'
		`, refundInternalID, event.StripeRefundID, event.StripeTaxRefundTransactionID); err != nil {
			return err
		}
		if restoreInventory {
			rows, err := tx.Query(ctx, `
				SELECT stone_id, quantity
				FROM order_items
				WHERE order_id = $1 AND inventory_mode = 'finite'
				FOR UPDATE
			`, orderID)
			if err != nil {
				return err
			}
			type orderItem struct {
				stoneID  int64
				quantity int
			}
			items := make([]orderItem, 0)
			for rows.Next() {
				var item orderItem
				if err := rows.Scan(&item.stoneID, &item.quantity); err != nil {
					rows.Close()
					return err
				}
				items = append(items, item)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			for _, item := range items {
				if _, err := tx.Exec(ctx, `
					UPDATE inventory
					SET on_hand = on_hand + $2, version = version + 1
					WHERE stone_id = $1
				`, item.stoneID, item.quantity); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE orders
			SET status = 'refunded', updated_at = now()
			WHERE id = $1 AND status IN ('paid', 'in_production', 'shipped', 'delivered')
		`, orderID); err != nil {
			return err
		}
		refundPublicID, err := uuid.Parse(event.RefundID)
		if err != nil {
			return err
		}
		if err := insertPaymentAuditAndOutbox(ctx, tx, "refund.succeeded", "refund", refundPublicID, map[string]any{"status": "succeeded"}); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE webhook_events SET processed_at = now() WHERE id = $1`, eventID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertPaymentAuditAndOutbox(ctx context.Context, tx pgx.Tx, action, targetType string, targetID uuid.UUID, after map[string]any) error {
	if err := insertPaymentAudit(ctx, tx, action, targetType, targetID, after); err != nil {
		return err
	}
	outboxPayload, err := json.Marshal(map[string]any{"action": action, "target_id": targetID.String()})
	if err != nil {
		return err
	}
	return notification.EnqueueTx(ctx, tx, action, json.RawMessage(outboxPayload))
}

func insertPaymentAudit(ctx context.Context, tx pgx.Tx, action, targetType string, targetID uuid.UUID, after map[string]any) error {
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return err
	}
	auditID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (public_id, action, target_type, target_public_id, after)
		VALUES ($1, $2, $3, $4, $5)
	`, auditID, action, targetType, targetID, afterJSON); err != nil {
		return err
	}
	return nil
}

func consumeSQLReservations(ctx context.Context, tx pgx.Tx, orderID int64) error {
	rows, err := tx.Query(ctx, `
		SELECT stone_id, quantity
		FROM inventory_reservations
		WHERE order_id = $1 AND status = 'active'
		FOR UPDATE
	`, orderID)
	if err != nil {
		return err
	}
	type reservation struct {
		stoneID  int64
		quantity int
	}
	reservations := make([]reservation, 0)
	for rows.Next() {
		var item reservation
		if err := rows.Scan(&item.stoneID, &item.quantity); err != nil {
			rows.Close()
			return err
		}
		reservations = append(reservations, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range reservations {
		tag, err := tx.Exec(ctx, `
			UPDATE inventory
			SET on_hand = on_hand - $2, reserved = reserved - $2, version = version + 1
			WHERE stone_id = $1 AND on_hand >= $2 AND reserved >= $2
		`, item.stoneID, item.quantity)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("inventory cannot be consumed")
		}
		tag, err = tx.Exec(ctx, `
			UPDATE inventory_reservations
			SET status = 'consumed'
			WHERE order_id = $1 AND stone_id = $2 AND status = 'active'
		`, orderID, item.stoneID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("reservation cannot be consumed")
		}
	}
	return nil
}

func releaseSQLReservations(ctx context.Context, tx pgx.Tx, orderID int64) error {
	rows, err := tx.Query(ctx, `
		SELECT stone_id, quantity
		FROM inventory_reservations
		WHERE order_id = $1 AND status = 'active'
		FOR UPDATE
	`, orderID)
	if err != nil {
		return err
	}
	type reservation struct {
		stoneID  int64
		quantity int
	}
	reservations := make([]reservation, 0)
	for rows.Next() {
		var item reservation
		if err := rows.Scan(&item.stoneID, &item.quantity); err != nil {
			rows.Close()
			return err
		}
		reservations = append(reservations, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range reservations {
		tag, err := tx.Exec(ctx, `
			UPDATE inventory
			SET reserved = reserved - $2, version = version + 1
			WHERE stone_id = $1 AND reserved >= $2
		`, item.stoneID, item.quantity)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("inventory cannot be released")
		}
		tag, err = tx.Exec(ctx, `
			UPDATE inventory_reservations
			SET status = 'released', released_at = now()
			WHERE order_id = $1 AND stone_id = $2 AND status = 'active'
		`, orderID, item.stoneID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("reservation cannot be released")
		}
	}
	return nil
}
