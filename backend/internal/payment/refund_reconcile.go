package payment

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrRefundForbidden      = errors.New("refund requires admin")
	ErrRefundPolicyRequired = errors.New("refund inventory policy required")
	ErrRefundNotFull        = errors.New("only full refunds are supported")
	ErrRefundInvalidState   = errors.New("order is not refundable")
	ErrRefundNotFound       = errors.New("refund not found")
)

const (
	RefundCreated   = "created"
	RefundSubmitted = "submitted"
	RefundSucceeded = "succeeded"
	RefundFailed    = "failed"
)

const (
	ProviderSucceeded = "succeeded"
	ProviderFailed    = "failed"
	ProviderUnknown   = "unknown"
)

type RefundOrder struct {
	ID               string
	Status           string
	TotalCents       int64
	RestoreInventory bool
	InventoryMode    string
}

type RefundRequest struct {
	ActorRole           string
	OrderID             string
	Reason              string
	AmountCents         int64
	AmountSet           bool
	RestoreInventory    bool
	RestoreInventorySet bool
}

type Refund struct {
	ID                     string
	OrderID                string
	AmountCents            int64
	RestoreInventory       bool
	Status                 string
	ProviderIdempotencyKey string
	StripeRefundID         string
}

type RefundEvent struct {
	ID             string
	RefundID       string
	StripeRefundID string
	Succeeded      bool
}

type RefundService struct {
	mu                sync.Mutex
	orders            map[string]RefundOrder
	refunds           map[string]*Refund
	events            map[string]struct{}
	stripeEvents      map[string]struct{}
	inventoryRestores map[string]int
	taxTransactions   map[string]int
	providerKeys      map[string][]string
	nextID            int
}

type RefundOperations interface {
	CreateRefund(context.Context, RefundRequest) (Refund, error)
	Retry(context.Context, string, string) error
}

func NewRefundService() *RefundService {
	return &RefundService{
		orders:            make(map[string]RefundOrder),
		refunds:           make(map[string]*Refund),
		events:            make(map[string]struct{}),
		stripeEvents:      make(map[string]struct{}),
		inventoryRestores: make(map[string]int),
		taxTransactions:   make(map[string]int),
		providerKeys:      make(map[string][]string),
	}
}

func (s *RefundService) RegisterOrder(order RefundOrder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[order.ID] = order
}

func (s *RefundService) CreateRefund(_ context.Context, request RefundRequest) (Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request.ActorRole != "admin" {
		return Refund{}, ErrRefundForbidden
	}
	if !request.RestoreInventorySet {
		return Refund{}, ErrRefundPolicyRequired
	}
	order, ok := s.orders[request.OrderID]
	if !ok {
		return Refund{}, ErrRefundInvalidState
	}
	switch order.Status {
	case "paid", "in_production", "shipped", "delivered":
	default:
		return Refund{}, ErrRefundInvalidState
	}
	if request.AmountSet && request.AmountCents != order.TotalCents {
		return Refund{}, ErrRefundNotFull
	}
	if existing := s.findOrderRefund(request.OrderID); existing != nil {
		return Refund{}, ErrRefundInvalidState
	}
	s.nextID++
	refundID := fmt.Sprintf("refund-%d", s.nextID)
	refund := &Refund{
		ID:                     refundID,
		OrderID:                request.OrderID,
		AmountCents:            order.TotalCents,
		RestoreInventory:       request.RestoreInventory,
		Status:                 RefundSubmitted,
		ProviderIdempotencyKey: "refund:" + request.OrderID,
	}
	s.refunds[refundID] = refund
	s.providerKeys[refundID] = append(s.providerKeys[refundID], refund.ProviderIdempotencyKey)
	return *refund, nil
}

func (s *RefundService) Reconcile(refundID, outcome string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	refund := s.refunds[refundID]
	if refund == nil {
		return ErrRefundNotFound
	}
	switch outcome {
	case ProviderSucceeded:
		s.markSucceeded(refund, "")
	case ProviderFailed:
		if refund.Status != RefundSucceeded {
			refund.Status = RefundFailed
		}
	case ProviderUnknown:
		return nil
	default:
		return errors.New("unknown provider outcome")
	}
	return nil
}

func (s *RefundService) MarkProviderFailed(refundID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	refund := s.refunds[refundID]
	if refund == nil {
		return ErrRefundNotFound
	}
	refund.Status = RefundFailed
	return nil
}

func (s *RefundService) Retry(refundID, actorRole string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actorRole != "admin" {
		return ErrRefundForbidden
	}
	refund := s.refunds[refundID]
	if refund == nil || refund.Status != RefundFailed {
		return ErrRefundInvalidState
	}
	refund.Status = RefundSubmitted
	s.providerKeys[refundID] = append(s.providerKeys[refundID], refund.ProviderIdempotencyKey)
	return nil
}

func (s *RefundService) HandleRefundEvent(event RefundEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.events[event.ID]; ok {
		return nil
	}
	if _, ok := s.stripeEvents[event.StripeRefundID]; ok {
		s.events[event.ID] = struct{}{}
		return nil
	}
	refund := s.refunds[event.RefundID]
	if refund == nil {
		return ErrRefundNotFound
	}
	s.events[event.ID] = struct{}{}
	s.stripeEvents[event.StripeRefundID] = struct{}{}
	if event.Succeeded {
		s.markSucceeded(refund, event.StripeRefundID)
	} else {
		refund.Status = RefundFailed
	}
	return nil
}

func (s *RefundService) markSucceeded(refund *Refund, stripeRefundID string) {
	if refund.Status == RefundSucceeded {
		return
	}
	refund.Status = RefundSucceeded
	refund.StripeRefundID = stripeRefundID
	s.taxTransactions[refund.ID]++
	if refund.RestoreInventory {
		s.inventoryRestores[refund.ID]++
	}
}

func (s *RefundService) findOrderRefund(orderID string) *Refund {
	for _, refund := range s.refunds {
		if refund.OrderID == orderID {
			return refund
		}
	}
	return nil
}

func (s *RefundService) RefundState(refundID string) Refund {
	s.mu.Lock()
	defer s.mu.Unlock()
	if refund := s.refunds[refundID]; refund != nil {
		return *refund
	}
	return Refund{}
}

func (s *RefundService) InventoryRestoreCount(refundID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inventoryRestores[refundID]
}

func (s *RefundService) TaxTransactionCount(refundID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.taxTransactions[refundID]
}

func (s *RefundService) ProviderKeys(refundID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.providerKeys[refundID]...)
}

type SQLRefundService struct {
	pool *pgxpool.Pool
}

func NewSQLRefundService(pool *pgxpool.Pool) *SQLRefundService {
	return &SQLRefundService{pool: pool}
}

func (s *SQLRefundService) CreateRefund(ctx context.Context, request RefundRequest) (Refund, error) {
	if request.ActorRole != "admin" {
		return Refund{}, ErrRefundForbidden
	}
	if !request.RestoreInventorySet || request.Reason == "" {
		return Refund{}, ErrRefundPolicyRequired
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Refund{}, err
	}
	defer tx.Rollback(ctx)

	var orderID int64
	var status string
	var total int64
	if err := tx.QueryRow(ctx, `
		SELECT id, status::text, total_cents
		FROM orders
		WHERE public_id = $1
		FOR UPDATE
	`, request.OrderID).Scan(&orderID, &status, &total); err != nil {
		return Refund{}, ErrRefundInvalidState
	}
	switch status {
	case "paid", "in_production", "shipped", "delivered":
	default:
		return Refund{}, ErrRefundInvalidState
	}
	if request.AmountSet && request.AmountCents != total {
		return Refund{}, ErrRefundNotFull
	}
	refundID, err := uuid.NewV7()
	if err != nil {
		return Refund{}, err
	}
	providerKey := "refund:" + request.OrderID
	var refund Refund
	err = tx.QueryRow(ctx, `
		INSERT INTO refunds (
			public_id, order_id, amount_cents, restore_inventory, reason,
			provider_idempotency_key, status
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'submitted')
		RETURNING public_id, amount_cents, restore_inventory, status, provider_idempotency_key
	`, refundID, orderID, total, request.RestoreInventory, request.Reason, providerKey).Scan(
		&refund.ID, &refund.AmountCents, &refund.RestoreInventory, &refund.Status, &refund.ProviderIdempotencyKey,
	)
	if err != nil {
		return Refund{}, err
	}
	refund.OrderID = request.OrderID
	if err := tx.Commit(ctx); err != nil {
		return Refund{}, err
	}
	return refund, nil
}

func (s *SQLRefundService) Retry(ctx context.Context, refundID, actorRole string) error {
	if actorRole != "admin" {
		return ErrRefundForbidden
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE refunds
		SET status = 'submitted', updated_at = now()
		WHERE public_id = $1 AND status = 'failed'
	`, refundID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRefundInvalidState
	}
	return nil
}
