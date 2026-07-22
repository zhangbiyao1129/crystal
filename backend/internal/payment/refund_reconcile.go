package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
)

var (
	ErrRefundForbidden           = errors.New("refund requires admin")
	ErrRefundPolicyRequired      = errors.New("refund inventory policy required")
	ErrRefundNotFull             = errors.New("only full refunds are supported")
	ErrRefundInvalidState        = errors.New("order is not refundable")
	ErrRefundNotFound            = errors.New("refund not found")
	ErrRefundIdempotencyRequired = errors.New("refund idempotency key required")
	ErrRefundIdempotencyConflict = errors.New("refund idempotency conflict")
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

type RefundProviderResult struct {
	Status                       string
	StripeRefundID               string
	StripeTaxRefundTransactionID string
	ErrorCode                    string
}

type RefundReconciliationProvider interface {
	ReconcileRefund(context.Context, string, int64) (RefundProviderResult, error)
}

type RefundOrder struct {
	ID               string
	Status           string
	TotalCents       int64
	RestoreInventory bool
	InventoryMode    string
}

type RefundRequest struct {
	ActorUserID         int64
	ActorRole           string
	OrderID             string
	Reason              string
	IdempotencyKey      string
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
	idempotency       map[string]refundIdempotencyValue
	nextID            int
}

type refundIdempotencyValue struct {
	hash   string
	refund Refund
}

type RefundOperations interface {
	CreateRefund(context.Context, RefundRequest) (Refund, error)
	Retry(context.Context, string, string, ...string) (Refund, error)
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
		idempotency:       make(map[string]refundIdempotencyValue),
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
	if request.IdempotencyKey == "" {
		return Refund{}, ErrRefundIdempotencyRequired
	}
	idempotencyKey := fmt.Sprintf("%d:/admin/refunds:%s", request.ActorUserID, request.IdempotencyKey)
	hash := refundRequestHash(request)
	if previous, ok := s.idempotency[idempotencyKey]; ok {
		if previous.hash != hash {
			return Refund{}, ErrRefundIdempotencyConflict
		}
		return previous.refund, nil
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
	s.idempotency[idempotencyKey] = refundIdempotencyValue{hash: hash, refund: *refund}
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

func (s *RefundService) Retry(_ context.Context, refundID, actorRole string, options ...string) (Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actorRole != "admin" {
		return Refund{}, ErrRefundForbidden
	}
	key, reason, actorUserID := retryOptions(options)
	idempotencyKey := fmt.Sprintf("%d:/admin/refunds/%s/retry:%s", actorUserID, refundID, key)
	retryHash := requestHashForRetry(refundID, reason)
	if key != "" {
		if previous, ok := s.idempotency[idempotencyKey]; ok {
			if previous.hash != retryHash {
				return Refund{}, ErrRefundIdempotencyConflict
			}
			return previous.refund, nil
		}
	}
	refund := s.refunds[refundID]
	if refund == nil || refund.Status != RefundFailed {
		return Refund{}, ErrRefundInvalidState
	}
	refund.Status = RefundSubmitted
	s.providerKeys[refundID] = append(s.providerKeys[refundID], refund.ProviderIdempotencyKey)
	if key != "" {
		s.idempotency[idempotencyKey] = refundIdempotencyValue{hash: retryHash, refund: *refund}
	}
	return *refund, nil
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

var (
	_ RefundOperations = (*RefundService)(nil)
	_ RefundOperations = (*SQLRefundService)(nil)
)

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
	if request.IdempotencyKey == "" {
		return Refund{}, ErrRefundIdempotencyRequired
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Refund{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockRefundIdempotencyKey(ctx, tx, request.ActorUserID, "/admin/refunds", request.IdempotencyKey); err != nil {
		return Refund{}, err
	}
	requestHashValue := refundRequestHash(request)
	var replayHash []byte
	var replayBody []byte
	err = tx.QueryRow(ctx, `
		SELECT request_hash, response_body
		FROM idempotency_records
		WHERE user_id = $1 AND route = '/admin/refunds' AND idempotency_key = $2
	`, request.ActorUserID, request.IdempotencyKey).Scan(&replayHash, &replayBody)
	if err == nil {
		if hex.EncodeToString(replayHash) != requestHashValue {
			return Refund{}, ErrRefundIdempotencyConflict
		}
		var refund Refund
		if err := json.Unmarshal(replayBody, &refund); err != nil {
			return Refund{}, err
		}
		return refund, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Refund{}, err
	}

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
	if err := insertPaymentAuditAndOutbox(ctx, tx, "refund.submitted", "refund", refundID, map[string]any{"status": "submitted"}); err != nil {
		return Refund{}, err
	}
	responseBody, err := json.Marshal(refund)
	if err != nil {
		return Refund{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO idempotency_records (
			user_id, route, idempotency_key, request_hash, response_status, response_body
		)
		VALUES ($1, '/admin/refunds', $2, decode($3, 'hex'), 201, $4)
	`, request.ActorUserID, request.IdempotencyKey, requestHashValue, responseBody); err != nil {
		return Refund{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Refund{}, err
	}
	return refund, nil
}

func (s *SQLRefundService) Retry(ctx context.Context, refundID, actorRole string, options ...string) (Refund, error) {
	if actorRole != "admin" {
		return Refund{}, ErrRefundForbidden
	}
	key, reason, actorUserID := retryOptions(options)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Refund{}, err
	}
	defer tx.Rollback(ctx)
	retryHash := requestHashForRetry(refundID, reason)
	if key != "" && actorUserID > 0 {
		if err := lockRefundIdempotencyKey(ctx, tx, actorUserID, "/admin/refunds/retry", key); err != nil {
			return Refund{}, err
		}
		var replayHash []byte
		var replayBody []byte
		err := tx.QueryRow(ctx, `
			SELECT request_hash, response_body
			FROM idempotency_records
			WHERE user_id = $1 AND route = '/admin/refunds/retry' AND idempotency_key = $2
		`, actorUserID, key).Scan(&replayHash, &replayBody)
		if err == nil {
			if hex.EncodeToString(replayHash) != retryHash {
				return Refund{}, ErrRefundIdempotencyConflict
			}
			var refund Refund
			if err := json.Unmarshal(replayBody, &refund); err != nil {
				return Refund{}, err
			}
			return refund, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Refund{}, err
		}
	}
	var refund Refund
	var internalOrderID int64
	var stripeRefundID *string
	err = tx.QueryRow(ctx, `
		UPDATE refunds
		SET status = 'submitted',
		    reason = CASE WHEN NULLIF($2, '') IS NULL THEN reason ELSE $2 END,
		    updated_at = now()
		WHERE public_id = $1 AND status = 'failed'
		RETURNING public_id, order_id, amount_cents, restore_inventory, status, provider_idempotency_key, stripe_refund_id
	`, refundID, reason).Scan(
		&refund.ID, &internalOrderID, &refund.AmountCents, &refund.RestoreInventory,
		&refund.Status, &refund.ProviderIdempotencyKey, &stripeRefundID,
	)
	if err != nil {
		return Refund{}, ErrRefundInvalidState
	}
	if err := tx.QueryRow(ctx, `SELECT public_id FROM orders WHERE id = $1`, internalOrderID).Scan(&refund.OrderID); err != nil {
		return Refund{}, err
	}
	if stripeRefundID != nil {
		refund.StripeRefundID = *stripeRefundID
	}
	if key != "" && actorUserID > 0 {
		responseBody, err := json.Marshal(refund)
		if err != nil {
			return Refund{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO idempotency_records (
				user_id, route, idempotency_key, request_hash, response_status, response_body
			)
			VALUES ($1, '/admin/refunds/retry', $2, decode($3, 'hex'), 200, $4)
		`, actorUserID, key, retryHash, responseBody); err != nil {
			return Refund{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Refund{}, err
	}
	return refund, nil
}

func refundRequestHash(request RefundRequest) string {
	request.IdempotencyKey = ""
	raw, _ := json.Marshal(request)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func retryOptions(options []string) (key, reason string, actorUserID int64) {
	if len(options) > 0 {
		key = options[0]
	}
	if len(options) > 1 {
		reason = options[1]
	}
	if len(options) > 2 {
		_, _ = fmt.Sscan(options[2], &actorUserID)
	}
	return key, reason, actorUserID
}

func requestHashForRetry(refundID, reason string) string {
	raw, _ := json.Marshal(struct {
		RefundID string `json:"refund_id"`
		Reason   string `json:"reason"`
	}{refundID, reason})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func lockRefundIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, route, key string) error {
	_, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, fmt.Sprintf("%d:%s:%s", userID, route, key))
	return err
}

func RunSQLRefundReconciliationOnce(ctx context.Context, pool *pgxpool.Pool, provider RefundReconciliationProvider) (int, error) {
	if provider == nil {
		return 0, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id, amount_cents, provider_idempotency_key
		FROM refunds
		WHERE status = 'submitted'
		ORDER BY id
		FOR UPDATE SKIP LOCKED
	`)
	if err != nil {
		return 0, err
	}
	type submittedRefund struct {
		id          int64
		amountCents int64
		providerKey string
	}
	refunds := make([]submittedRefund, 0)
	for rows.Next() {
		var refund submittedRefund
		if err := rows.Scan(&refund.id, &refund.amountCents, &refund.providerKey); err != nil {
			rows.Close()
			return 0, err
		}
		refunds = append(refunds, refund)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	processed := 0
	for _, refund := range refunds {
		result, err := provider.ReconcileRefund(ctx, refund.providerKey, refund.amountCents)
		if err != nil || result.Status == ProviderUnknown {
			continue
		}
		if err := applySQLRefundProviderResult(ctx, pool, refund.id, result); err != nil {
			return processed, err
		}
		processed++
	}
	return processed, nil
}

func applySQLRefundProviderResult(ctx context.Context, pool *pgxpool.Pool, refundID int64, result RefundProviderResult) error {
	if result.Status != ProviderSucceeded && result.Status != ProviderFailed {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var orderID int64
	var status string
	var restoreInventory bool
	if err := tx.QueryRow(ctx, `
		SELECT order_id, status::text, restore_inventory
		FROM refunds
		WHERE id = $1
		FOR UPDATE
	`, refundID).Scan(&orderID, &status, &restoreInventory); err != nil {
		return err
	}
	if status != RefundSubmitted {
		return tx.Commit(ctx)
	}

	if result.Status == ProviderFailed {
		_, err = tx.Exec(ctx, `
			UPDATE refunds
			SET status = 'failed',
			    last_provider_error_code = NULLIF($2, ''),
			    updated_at = now()
			WHERE id = $1 AND status = 'submitted'
		`, refundID, result.ErrorCode)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx, `
		UPDATE refunds
		SET status = 'succeeded',
		    stripe_refund_id = NULLIF($2, ''),
		    stripe_tax_refund_transaction_id = NULLIF($3, ''),
		    updated_at = now()
		WHERE id = $1 AND status = 'submitted'
	`, refundID, result.StripeRefundID, result.StripeTaxRefundTransactionID)
	if err != nil {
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
	if err := notification.EnqueueTx(ctx, tx, "refund.succeeded", map[string]any{"refund_id": refundID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
