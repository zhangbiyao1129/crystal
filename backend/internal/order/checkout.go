package order

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/tax"
)

var (
	ErrCartEmpty                  = errors.New("cart is empty")
	ErrAddressRequired            = errors.New("shipping address is required")
	ErrTaxUnavailable             = errors.New("tax unavailable")
	ErrIdempotencyConflict        = errors.New("idempotency conflict")
	ErrQuoteMismatch              = errors.New("checkout quote mismatch")
	ErrQuoteExpired               = errors.New("checkout quote expired")
	ErrNativeAssociationForbidden = errors.New("native association forbidden")
	ErrPaymentProviderUnavailable = errors.New("payment provider unavailable")
)

type CheckoutItem struct {
	StoneID        int64         `json:"stone_id"`
	Quantity       int           `json:"quantity"`
	UnitPriceCents int64         `json:"unit_price_cents"`
	Mode           InventoryMode `json:"inventory_mode"`
}

type CartSnapshot struct {
	ID     uuid.UUID
	UserID int64
	Items  []CheckoutItem
}

type CheckoutQuoteRequest struct {
	UserID         int64
	CartID         uuid.UUID
	AddressID      uuid.UUID
	IdempotencyKey string
}

type CheckoutQuote struct {
	ID               uuid.UUID        `json:"id"`
	UserID           int64            `json:"user_id"`
	CartID           uuid.UUID        `json:"cart_id"`
	AddressID        uuid.UUID        `json:"shipping_address_id"`
	CartSnapshotHash string           `json:"cart_snapshot_hash"`
	SourceQuoteIDs   []uuid.UUID      `json:"source_quote_ids"`
	Items            []CheckoutItem   `json:"items"`
	Currency         string           `json:"currency"`
	SubtotalCents    int64            `json:"subtotal_cents"`
	ShippingCents    int64            `json:"shipping_cents"`
	TaxCents         int64            `json:"tax_cents"`
	TotalCents       int64            `json:"total_cents"`
	TaxCalculationID string           `json:"tax_calculation_id"`
	TaxBreakdown     map[string]int64 `json:"tax_breakdown"`
	ExpiresAt        time.Time        `json:"expires_at"`
}

type PaymentIntentRequest struct {
	UserID         int64
	CartID         uuid.UUID
	AddressID      uuid.UUID
	QuoteID        uuid.UUID
	IdempotencyKey string
	Native         *NativeAssociation
}

type PaymentIntentResult struct {
	ProviderID   string
	ClientSecret string
	AmountCents  int64
}

type PaymentIntentResponse struct {
	OrderID      uuid.UUID `json:"order_id"`
	ClientSecret string    `json:"client_secret"`
}

type OrderStatus string

const (
	OrderPendingPayment OrderStatus = "pending_payment"
	OrderPaid           OrderStatus = "paid"
	OrderInProduction   OrderStatus = "in_production"
	OrderShipped        OrderStatus = "shipped"
	OrderDelivered      OrderStatus = "delivered"
	OrderCancelled      OrderStatus = "cancelled"
	OrderRefunded       OrderStatus = "refunded"
)

type NativeAssociation struct {
	UserID           int64 `json:"-"`
	BuildID          string
	Platform         string
	DeviceIDHash     string
	Physical         bool
	AttestationToken string `json:"-"`
}

type Order struct {
	ID            uuid.UUID
	UserID        int64
	Status        OrderStatus
	Items         []CheckoutItem
	SubtotalCents int64
	ShippingCents int64
	TaxCents      int64
	TotalCents    int64
	Address       ShippingAddress
	QuoteID       uuid.UUID
	Native        *NativeAssociation
	CreatedAt     time.Time
}

type PaymentIntentProvider interface {
	Create(context.Context, string, int64) (PaymentIntentResult, error)
}

type CheckoutOperations interface {
	RepriceCheckout(context.Context, CheckoutQuoteRequest) (CheckoutQuote, error)
	CreatePaymentIntent(context.Context, PaymentIntentRequest) (PaymentIntentResponse, error)
}

type CheckoutService struct {
	mu                     sync.Mutex
	taxProvider            tax.Provider
	paymentProvider        PaymentIntentProvider
	attestationConsumer    NativeAttestationConsumer
	now                    func() time.Time
	shippingCents          int64
	carts                  map[uuid.UUID]CartSnapshot
	addresses              map[uuid.UUID]ShippingAddress
	quotes                 map[uuid.UUID]CheckoutQuote
	orders                 map[uuid.UUID]Order
	quoteIdempotency       map[string]idempotencyValue
	paymentIdempotency     map[string]idempotencyValue
	failPaymentPersistence bool
}

type NativeAttestationConsumer func(context.Context, string, NativeAssociation) error
type NativeAttestationTxConsumer func(context.Context, pgx.Tx, string, NativeAssociation, uuid.UUID) error

type idempotencyValue struct {
	hash  string
	value any
}

func NewCheckoutService(taxProvider tax.Provider, paymentProvider PaymentIntentProvider, now func() time.Time) *CheckoutService {
	if now == nil {
		now = time.Now
	}
	return &CheckoutService{
		taxProvider:        taxProvider,
		paymentProvider:    paymentProvider,
		now:                now,
		shippingCents:      500,
		carts:              make(map[uuid.UUID]CartSnapshot),
		addresses:          make(map[uuid.UUID]ShippingAddress),
		quotes:             make(map[uuid.UUID]CheckoutQuote),
		orders:             make(map[uuid.UUID]Order),
		quoteIdempotency:   make(map[string]idempotencyValue),
		paymentIdempotency: make(map[string]idempotencyValue),
	}
}

func (s *CheckoutService) PutCart(cart CartSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cart.Items = append([]CheckoutItem(nil), cart.Items...)
	s.carts[cart.ID] = cart
}

func (s *CheckoutService) PutAddress(address ShippingAddress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addresses[address.PublicID] = address
}

func (s *CheckoutService) RepriceCheckout(ctx context.Context, request CheckoutQuoteRequest) (CheckoutQuote, error) {
	if request.IdempotencyKey == "" {
		return CheckoutQuote{}, fmt.Errorf("%w: idempotency key is required", ErrIdempotencyConflict)
	}
	hash := requestHash(request)
	key := fmt.Sprintf("%d:/checkout/quote:%s", request.UserID, request.IdempotencyKey)

	s.mu.Lock()
	if previous, ok := s.quoteIdempotency[key]; ok {
		s.mu.Unlock()
		if previous.hash != hash {
			return CheckoutQuote{}, ErrIdempotencyConflict
		}
		return previous.value.(CheckoutQuote), nil
	}
	cart, cartOK := s.carts[request.CartID]
	address, addressOK := s.addresses[request.AddressID]
	s.mu.Unlock()

	if !cartOK || cart.UserID != request.UserID {
		return CheckoutQuote{}, ErrQuoteMismatch
	}
	if !addressOK || address.UserID != request.UserID {
		return CheckoutQuote{}, ErrAddressRequired
	}
	if len(cart.Items) == 0 {
		return CheckoutQuote{}, ErrCartEmpty
	}

	subtotal := int64(0)
	for _, item := range cart.Items {
		if item.Quantity <= 0 || item.UnitPriceCents < 0 {
			return CheckoutQuote{}, fmt.Errorf("%w: invalid checkout item", ErrQuoteMismatch)
		}
		subtotal += int64(item.Quantity) * item.UnitPriceCents
	}
	taxResult, err := s.taxProvider.Calculate(ctx, tax.Request{
		Currency:       "USD",
		SubtotalCents:  subtotal,
		ShippingCents:  s.shippingCents,
		AddressCountry: address.Country,
		AddressState:   address.State,
		Items:          toTaxItems(cart.Items),
	})
	if err != nil {
		return CheckoutQuote{}, ErrTaxUnavailable
	}
	id, err := uuid.NewV7()
	if err != nil {
		return CheckoutQuote{}, err
	}
	quote := CheckoutQuote{
		ID:               id,
		UserID:           request.UserID,
		CartID:           request.CartID,
		AddressID:        request.AddressID,
		CartSnapshotHash: hashCartItems(cart.Items),
		Items:            append([]CheckoutItem(nil), cart.Items...),
		Currency:         "USD",
		SubtotalCents:    subtotal,
		ShippingCents:    s.shippingCents,
		TaxCents:         taxResult.TaxCents,
		TotalCents:       subtotal + s.shippingCents + taxResult.TaxCents,
		TaxCalculationID: taxResult.CalculationID,
		TaxBreakdown:     copyTaxBreakdown(taxResult.Breakdown),
		ExpiresAt:        s.now().Add(30 * time.Minute),
	}

	s.mu.Lock()
	s.quotes[id] = quote
	s.quoteIdempotency[key] = idempotencyValue{hash: hash, value: quote}
	s.mu.Unlock()
	return quote, nil
}

func (s *CheckoutService) CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntentResponse, error) {
	if request.IdempotencyKey == "" {
		return PaymentIntentResponse{}, fmt.Errorf("%w: idempotency key is required", ErrIdempotencyConflict)
	}
	hash := requestHash(request)
	key := fmt.Sprintf("%d:/checkout/payment-intent:%s", request.UserID, request.IdempotencyKey)

	s.mu.Lock()
	defer s.mu.Unlock()
	if previous, ok := s.paymentIdempotency[key]; ok {
		if previous.hash != hash {
			return PaymentIntentResponse{}, ErrIdempotencyConflict
		}
		return previous.value.(PaymentIntentResponse), nil
	}
	quote, ok := s.quotes[request.QuoteID]
	if !ok || quote.UserID != request.UserID || quote.CartID != request.CartID || quote.AddressID != request.AddressID {
		return PaymentIntentResponse{}, ErrQuoteMismatch
	}
	if !s.now().Before(quote.ExpiresAt) {
		return PaymentIntentResponse{}, ErrQuoteExpired
	}
	cart, ok := s.carts[request.CartID]
	if !ok || cart.UserID != request.UserID || hashCartItems(cart.Items) != quote.CartSnapshotHash {
		return PaymentIntentResponse{}, ErrQuoteMismatch
	}
	if request.Native != nil {
		if err := ValidateNativeAssociation(Order{Native: request.Native}, request.Native); err != nil {
			return PaymentIntentResponse{}, err
		}
		if request.Native.AttestationToken == "" || s.attestationConsumer == nil {
			return PaymentIntentResponse{}, ErrNativeAssociationForbidden
		}
		if err := s.attestationConsumer(ctx, request.Native.AttestationToken, *request.Native); err != nil {
			return PaymentIntentResponse{}, err
		}
	}
	if s.paymentProvider == nil {
		return PaymentIntentResponse{}, errors.New("payment provider is required")
	}

	providerKey := stableProviderKey(request.UserID, "/checkout/payment-intent", request.IdempotencyKey)
	providerResult, err := s.paymentProvider.Create(ctx, providerKey, quote.TotalCents)
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	orderID, err := uuid.NewV7()
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	order := Order{
		ID:            orderID,
		UserID:        request.UserID,
		Status:        OrderPendingPayment,
		Items:         append([]CheckoutItem(nil), quote.Items...),
		SubtotalCents: quote.SubtotalCents,
		ShippingCents: quote.ShippingCents,
		TaxCents:      quote.TaxCents,
		TotalCents:    quote.TotalCents,
		QuoteID:       quote.ID,
		Native:        copyNativeAssociation(request.Native),
		CreatedAt:     s.now(),
	}

	if s.failPaymentPersistence {
		s.failPaymentPersistence = false
		return PaymentIntentResponse{}, errors.New("payment persistence failed")
	}
	s.orders[orderID] = order
	response := PaymentIntentResponse{OrderID: orderID, ClientSecret: providerResult.ClientSecret}
	s.paymentIdempotency[key] = idempotencyValue{hash: hash, value: response}
	return response, nil
}

func (s *CheckoutService) FailNextPaymentIntentPersistence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failPaymentPersistence = true
}

func (s *CheckoutService) SetNativeAttestationConsumer(consumer NativeAttestationConsumer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attestationConsumer = consumer
}

func (s *CheckoutService) Order(id uuid.UUID) (Order, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order, ok := s.orders[id]
	if !ok {
		return Order{}, false
	}
	order.Items = append([]CheckoutItem(nil), order.Items...)
	order.Native = copyNativeAssociation(order.Native)
	return order, true
}

func ValidateNativeAssociation(order Order, request *NativeAssociation) error {
	if order.Native == nil {
		if request == nil {
			return nil
		}
		return ErrNativeAssociationForbidden
	}
	if request == nil ||
		order.Native.BuildID != request.BuildID ||
		order.Native.Platform != request.Platform ||
		order.Native.DeviceIDHash != request.DeviceIDHash ||
		order.Native.Physical != request.Physical {
		return ErrNativeAssociationForbidden
	}
	return nil
}

func FilterOrdersByNativeAssociation(orders []Order, request *NativeAssociation) []Order {
	if request == nil {
		return append([]Order(nil), orders...)
	}
	filtered := make([]Order, 0, len(orders))
	for _, order := range orders {
		if ValidateNativeAssociation(order, request) == nil {
			filtered = append(filtered, order)
		}
	}
	return filtered
}

func requestHash(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func stableProviderKey(userID int64, route, apiKey string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", userID, route, apiKey)))
	return "payment-intent:" + hex.EncodeToString(sum[:])
}

func toTaxItems(items []CheckoutItem) []tax.LineItem {
	result := make([]tax.LineItem, 0, len(items))
	for _, item := range items {
		result = append(result, tax.LineItem{StoneID: item.StoneID, Quantity: item.Quantity, UnitPriceCents: item.UnitPriceCents})
	}
	return result
}

func copyTaxBreakdown(value map[string]int64) map[string]int64 {
	if value == nil {
		return nil
	}
	result := make(map[string]int64, len(value))
	for key, amount := range value {
		result[key] = amount
	}
	return result
}

func copyNativeAssociation(value *NativeAssociation) *NativeAssociation {
	if value == nil {
		return nil
	}
	copy := *value
	copy.UserID = 0
	copy.AttestationToken = ""
	return &copy
}

func hashCartItems(items []CheckoutItem) string {
	raw, _ := json.Marshal(items)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type cartQuoteSnapshot struct {
	QuoteID uuid.UUID       `json:"quote_id"`
	Items   json.RawMessage `json:"items"`
}

func hashCartQuoteSnapshots(snapshots []cartQuoteSnapshot) string {
	raw, _ := json.Marshal(snapshots)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type SQLCheckoutService struct {
	pool                  *pgxpool.Pool
	taxProvider           tax.Provider
	paymentProvider       PaymentIntentProvider
	attestationConsumer   NativeAttestationConsumer
	attestationTxConsumer NativeAttestationTxConsumer
	now                   func() time.Time
	shippingCents         int64
}

func NewSQLCheckoutService(pool *pgxpool.Pool, taxProvider tax.Provider, paymentProvider PaymentIntentProvider, now func() time.Time) *SQLCheckoutService {
	if now == nil {
		now = time.Now
	}
	return &SQLCheckoutService{
		pool: pool, taxProvider: taxProvider, paymentProvider: paymentProvider,
		now: now, shippingCents: 500,
	}
}

func (s *SQLCheckoutService) RepriceCheckout(ctx context.Context, request CheckoutQuoteRequest) (CheckoutQuote, error) {
	if request.IdempotencyKey == "" {
		return CheckoutQuote{}, fmt.Errorf("%w: idempotency key is required", ErrIdempotencyConflict)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CheckoutQuote{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockSQLIdempotencyKey(ctx, tx, request.UserID, "/checkout/quote", request.IdempotencyKey); err != nil {
		return CheckoutQuote{}, err
	}

	var replayHash []byte
	var replayStatus int
	var replayBody []byte
	err = tx.QueryRow(ctx, `
		SELECT request_hash, response_status, response_body
		FROM idempotency_records
		WHERE user_id = $1 AND route = '/checkout/quote' AND idempotency_key = $2
	`, request.UserID, request.IdempotencyKey).Scan(&replayHash, &replayStatus, &replayBody)
	if err == nil {
		if hex.EncodeToString(replayHash) != requestHash(request) {
			return CheckoutQuote{}, ErrIdempotencyConflict
		}
		var quote CheckoutQuote
		if err := json.Unmarshal(replayBody, &quote); err != nil {
			return CheckoutQuote{}, err
		}
		return quote, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutQuote{}, err
	}

	var cartPublicID uuid.UUID
	rows, err := tx.Query(ctx, `
		SELECT c.public_id, q.public_id, q.item_snapshot
		FROM carts c
		JOIN cart_items ci ON ci.cart_id = c.id
		JOIN quotes q ON q.id = ci.quote_id
		WHERE c.public_id = $1
		  AND c.user_id = $2
		  AND q.kind = 'design'
		  AND q.expires_at > now()
		ORDER BY ci.id
	`, request.CartID, request.UserID)
	if err != nil {
		return CheckoutQuote{}, err
	}
	items := make([]CheckoutItem, 0)
	sourceQuoteIDs := make([]uuid.UUID, 0)
	cartSnapshots := make([]cartQuoteSnapshot, 0)
	itemIndexes := make(map[int64]int)
	type sourceQuoteSnapshot struct {
		publicID uuid.UUID
		items    json.RawMessage
	}
	sourceSnapshots := make([]sourceQuoteSnapshot, 0)
	for rows.Next() {
		var sourceID uuid.UUID
		var snapshot []byte
		if err := rows.Scan(&cartPublicID, &sourceID, &snapshot); err != nil {
			rows.Close()
			return CheckoutQuote{}, err
		}
		sourceQuoteIDs = append(sourceQuoteIDs, sourceID)
		cartSnapshots = append(cartSnapshots, cartQuoteSnapshot{
			QuoteID: sourceID,
			Items:   append(json.RawMessage(nil), snapshot...),
		})
		sourceSnapshots = append(sourceSnapshots, sourceQuoteSnapshot{
			publicID: sourceID,
			items:    append(json.RawMessage(nil), snapshot...),
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CheckoutQuote{}, err
	}
	rows.Close()

	for _, source := range sourceSnapshots {
		var lines []struct {
			StoneID        uuid.UUID `json:"stone_id"`
			BeadCount      int       `json:"bead_count"`
			UnitPriceCents int64     `json:"unit_price_cents"`
		}
		if err := json.Unmarshal(source.items, &lines); err != nil {
			return CheckoutQuote{}, err
		}
		for _, line := range lines {
			var stoneID int64
			var mode string
			if err := tx.QueryRow(ctx, `
				SELECT id, inventory_mode::text FROM stones WHERE public_id = $1 AND active
			`, line.StoneID).Scan(&stoneID, &mode); err != nil {
				return CheckoutQuote{}, err
			}
			item := CheckoutItem{
				StoneID: stoneID, Quantity: line.BeadCount,
				UnitPriceCents: line.UnitPriceCents, Mode: InventoryMode(mode),
			}
			if index, ok := itemIndexes[stoneID]; ok {
				if items[index].UnitPriceCents != item.UnitPriceCents || items[index].Mode != item.Mode {
					return CheckoutQuote{}, ErrQuoteMismatch
				}
				items[index].Quantity += item.Quantity
				continue
			}
			itemIndexes[stoneID] = len(items)
			items = append(items, item)
		}
	}
	if cartPublicID == uuid.Nil || len(items) == 0 {
		return CheckoutQuote{}, ErrCartEmpty
	}

	var address ShippingAddress
	if err := tx.QueryRow(ctx, `
		SELECT public_id, user_id, recipient_name, line1, COALESCE(line2, ''),
		       city, state, postal_code, country, phone, created_at, updated_at
		FROM shipping_addresses
		WHERE public_id = $1 AND user_id = $2
	`, request.AddressID, request.UserID).Scan(
		&address.PublicID, &address.UserID, &address.RecipientName, &address.Line1,
		&address.Line2, &address.City, &address.State, &address.PostalCode,
		&address.Country, &address.Phone, &address.CreatedAt, &address.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CheckoutQuote{}, ErrAddressRequired
		}
		return CheckoutQuote{}, err
	}

	subtotal := int64(0)
	for _, item := range items {
		subtotal += int64(item.Quantity) * item.UnitPriceCents
	}
	taxResult, err := s.taxProvider.Calculate(ctx, tax.Request{
		Currency: "USD", SubtotalCents: subtotal, ShippingCents: s.shippingCents,
		AddressCountry: address.Country, AddressState: address.State, Items: toTaxItems(items),
	})
	if err != nil {
		return CheckoutQuote{}, ErrTaxUnavailable
	}
	publicID, err := uuid.NewV7()
	if err != nil {
		return CheckoutQuote{}, err
	}
	quote := CheckoutQuote{
		ID: publicID, UserID: request.UserID, CartID: request.CartID, AddressID: request.AddressID,
		CartSnapshotHash: hashCartQuoteSnapshots(cartSnapshots),
		SourceQuoteIDs:   sourceQuoteIDs, Items: items, Currency: "USD", SubtotalCents: subtotal,
		ShippingCents: s.shippingCents, TaxCents: taxResult.TaxCents,
		TotalCents:       subtotal + s.shippingCents + taxResult.TaxCents,
		TaxCalculationID: taxResult.CalculationID, TaxBreakdown: copyTaxBreakdown(taxResult.Breakdown),
		ExpiresAt: s.now().Add(30 * time.Minute),
	}
	itemSnapshot, err := json.Marshal(quote.Items)
	if err != nil {
		return CheckoutQuote{}, err
	}
	addressSnapshot, err := json.Marshal(address)
	if err != nil {
		return CheckoutQuote{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO quotes (
			public_id, kind, cart_public_id, shipping_address_public_id,
			cart_snapshot_hash, source_quote_public_ids, item_snapshot, address_snapshot,
			currency, tax_breakdown, stripe_tax_calculation_id, subtotal_cents,
			shipping_cents, tax_cents, total_cents, expires_at
		)
		VALUES ($1, 'checkout', $2, $3, decode($4, 'hex'), $5, $6, $7, $8, $9,
		        $10, $11, $12, $13, $14, $15)
	`, quote.ID, quote.CartID, quote.AddressID, quote.CartSnapshotHash, sourceQuoteIDs,
		itemSnapshot, addressSnapshot, quote.Currency, taxResult.Breakdown, taxResult.CalculationID,
		quote.SubtotalCents, quote.ShippingCents, quote.TaxCents, quote.TotalCents, quote.ExpiresAt); err != nil {
		return CheckoutQuote{}, err
	}
	responseBody, err := json.Marshal(quote)
	if err != nil {
		return CheckoutQuote{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO idempotency_records (
			user_id, route, idempotency_key, request_hash, response_status, response_body
		)
		VALUES ($1, '/checkout/quote', $2, decode($3, 'hex'), 200, $4)
	`, request.UserID, request.IdempotencyKey, requestHash(request), responseBody); err != nil {
		return CheckoutQuote{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CheckoutQuote{}, err
	}
	return quote, nil
}

func (s *SQLCheckoutService) CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntentResponse, error) {
	if s.paymentProvider == nil {
		return PaymentIntentResponse{}, ErrPaymentProviderUnavailable
	}
	if request.IdempotencyKey == "" {
		return PaymentIntentResponse{}, fmt.Errorf("%w: idempotency key is required", ErrIdempotencyConflict)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockSQLIdempotencyKey(ctx, tx, request.UserID, "/checkout/payment-intent", request.IdempotencyKey); err != nil {
		return PaymentIntentResponse{}, err
	}

	requestHashValue := requestHash(request)
	var replayHash []byte
	var replayBody []byte
	err = tx.QueryRow(ctx, `
		SELECT request_hash, response_body
		FROM idempotency_records
		WHERE user_id = $1 AND route = '/checkout/payment-intent' AND idempotency_key = $2
	`, request.UserID, request.IdempotencyKey).Scan(&replayHash, &replayBody)
	if err == nil {
		if hex.EncodeToString(replayHash) != requestHashValue {
			return PaymentIntentResponse{}, ErrIdempotencyConflict
		}
		var response PaymentIntentResponse
		if err := json.Unmarshal(replayBody, &response); err != nil {
			return PaymentIntentResponse{}, err
		}
		return response, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return PaymentIntentResponse{}, err
	}

	var quote CheckoutQuote
	var itemSnapshot, addressSnapshot, taxBreakdown, cartSnapshotHash []byte
	var quoteKind string
	err = tx.QueryRow(ctx, `
		SELECT q.public_id, q.cart_public_id, q.shipping_address_public_id, q.kind::text,
		       q.cart_snapshot_hash, item_snapshot, address_snapshot, tax_breakdown, currency,
		       subtotal_cents, shipping_cents, tax_cents, total_cents,
		       stripe_tax_calculation_id, expires_at
		FROM quotes q
		JOIN carts c ON c.public_id = q.cart_public_id AND c.user_id = $4
		JOIN shipping_addresses sa ON sa.public_id = q.shipping_address_public_id AND sa.user_id = $4
		WHERE q.public_id = $1
		  AND q.kind = 'checkout'
		  AND q.cart_public_id = $2
		  AND q.shipping_address_public_id = $3
		  AND q.expires_at > now()
		  FOR UPDATE
	`, request.QuoteID, request.CartID, request.AddressID, request.UserID).Scan(
		&quote.ID, &quote.CartID, &quote.AddressID, &quoteKind, &cartSnapshotHash,
		&itemSnapshot, &addressSnapshot, &taxBreakdown, &quote.Currency,
		&quote.SubtotalCents, &quote.ShippingCents, &quote.TaxCents, &quote.TotalCents,
		&quote.TaxCalculationID, &quote.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentIntentResponse{}, ErrQuoteMismatch
	}
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	if quoteKind != "checkout" {
		return PaymentIntentResponse{}, ErrQuoteMismatch
	}
	if err := json.Unmarshal(itemSnapshot, &quote.Items); err != nil {
		return PaymentIntentResponse{}, err
	}
	quote.CartSnapshotHash = hex.EncodeToString(cartSnapshotHash)
	currentCartSnapshots, err := loadCartQuoteSnapshots(ctx, tx, request.CartID, request.UserID)
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	if hashCartQuoteSnapshots(currentCartSnapshots) != quote.CartSnapshotHash {
		return PaymentIntentResponse{}, ErrQuoteMismatch
	}
	if request.Native != nil {
		if request.Native.AttestationToken == "" || (s.attestationConsumer == nil && s.attestationTxConsumer == nil) {
			return PaymentIntentResponse{}, ErrNativeAssociationForbidden
		}
		if s.attestationTxConsumer != nil {
			if err := s.attestationTxConsumer(ctx, tx, request.Native.AttestationToken, *request.Native, request.QuoteID); err != nil {
				return PaymentIntentResponse{}, err
			}
		} else if err := s.attestationConsumer(ctx, request.Native.AttestationToken, *request.Native); err != nil {
			return PaymentIntentResponse{}, err
		}
	}

	providerKey := stableProviderKey(request.UserID, "/checkout/payment-intent", request.IdempotencyKey)
	orderID, err := uuid.NewV7()
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO orders (
			public_id, user_id, status, currency, subtotal_cents, shipping_cents,
			tax_cents, total_cents, address_snapshot, quote_snapshot,
			native_build_id, native_platform, native_device_id_hash, native_is_physical,
			stripe_tax_calculation_id, tax_breakdown
		)
		VALUES ($1, $2, 'pending_payment', $3, $4, $5, $6, $7, $8, $9,
		        $10, $11, $12, $13, $14, $15)
	`, orderID, request.UserID, quote.Currency, quote.SubtotalCents, quote.ShippingCents,
		quote.TaxCents, quote.TotalCents, addressSnapshot, mustMarshalCheckoutQuoteSnapshot(quote),
		nativeBuildID(request.Native), nativePlatform(request.Native), nativeDeviceHash(request.Native),
		nativeIsPhysical(request.Native), quote.TaxCalculationID, taxBreakdown); err != nil {
		return PaymentIntentResponse{}, err
	}

	for _, item := range quote.Items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_items (order_id, stone_id, inventory_mode, stone_snapshot, quantity, unit_price_cents)
				VALUES (
					(SELECT id FROM orders WHERE public_id = $1),
					$2::bigint, ($3::text)::inventory_mode,
					jsonb_build_object('stone_id', $2::bigint, 'inventory_mode', $3::text),
					$4, $5
				)
		`, orderID, item.StoneID, item.Mode, item.Quantity, item.UnitPriceCents); err != nil {
			return PaymentIntentResponse{}, err
		}
		if item.Mode != InventoryFinite {
			continue
		}
		var available int
		if err := tx.QueryRow(ctx, `
			SELECT on_hand - reserved
			FROM inventory
			WHERE stone_id = $1
			FOR UPDATE
		`, item.StoneID).Scan(&available); err != nil {
			return PaymentIntentResponse{}, ErrInventoryUnavailable
		}
		if available < item.Quantity {
			return PaymentIntentResponse{}, ErrInventoryUnavailable
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inventory
			SET reserved = reserved + $2, version = version + 1
			WHERE stone_id = $1
		`, item.StoneID, item.Quantity); err != nil {
			return PaymentIntentResponse{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_reservations (order_id, stone_id, quantity, expires_at)
			VALUES ((SELECT id FROM orders WHERE public_id = $1), $2, $3, now() + interval '30 minutes')
		`, orderID, item.StoneID, item.Quantity); err != nil {
			return PaymentIntentResponse{}, err
		}
	}
	providerResult, err := s.paymentProvider.Create(ctx, providerKey, quote.TotalCents)
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO payment_attempts (order_id, provider_idempotency_key, stripe_payment_intent_id, status)
		VALUES ((SELECT id FROM orders WHERE public_id = $1), $2, $3, 'requires_payment')
	`, orderID, providerKey, providerResult.ProviderID); err != nil {
		return PaymentIntentResponse{}, err
	}
	response := PaymentIntentResponse{OrderID: orderID, ClientSecret: providerResult.ClientSecret}
	responseBody, err := json.Marshal(response)
	if err != nil {
		return PaymentIntentResponse{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO idempotency_records (
			user_id, route, idempotency_key, request_hash, response_status, response_body
		)
		VALUES ($1, '/checkout/payment-intent', $2, decode($3, 'hex'), 201, $4)
	`, request.UserID, request.IdempotencyKey, requestHashValue, responseBody); err != nil {
		return PaymentIntentResponse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PaymentIntentResponse{}, err
	}
	return response, nil
}

func (s *SQLCheckoutService) SetNativeAttestationConsumer(consumer NativeAttestationConsumer) {
	s.attestationConsumer = consumer
}

func (s *SQLCheckoutService) SetNativeAttestationTxConsumer(consumer NativeAttestationTxConsumer) {
	s.attestationTxConsumer = consumer
}

func loadCartQuoteSnapshots(ctx context.Context, tx pgx.Tx, cartID uuid.UUID, userID int64) ([]cartQuoteSnapshot, error) {
	rows, err := tx.Query(ctx, `
		SELECT q.public_id, q.item_snapshot
		FROM carts c
		JOIN cart_items ci ON ci.cart_id = c.id
		JOIN quotes q ON q.id = ci.quote_id
		WHERE c.public_id = $1
		  AND c.user_id = $2
		  AND q.kind = 'design'
		  AND q.expires_at > now()
		ORDER BY ci.id
	`, cartID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	snapshots := make([]cartQuoteSnapshot, 0)
	for rows.Next() {
		var snapshot cartQuoteSnapshot
		if err := rows.Scan(&snapshot.QuoteID, &snapshot.Items); err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, rows.Err()
}

func mustMarshalCheckoutQuoteSnapshot(quote CheckoutQuote) []byte {
	value := struct {
		CheckoutQuoteID uuid.UUID      `json:"checkout_quote_id"`
		CartID          uuid.UUID      `json:"cart_id"`
		AddressID       uuid.UUID      `json:"shipping_address_id"`
		SourceQuoteIDs  []uuid.UUID    `json:"source_quote_ids"`
		Items           []CheckoutItem `json:"items"`
		Currency        string         `json:"currency"`
		SubtotalCents   int64          `json:"subtotal_cents"`
		ShippingCents   int64          `json:"shipping_cents"`
		TaxCents        int64          `json:"tax_cents"`
		TotalCents      int64          `json:"total_cents"`
	}{
		CheckoutQuoteID: quote.ID,
		CartID:          quote.CartID,
		AddressID:       quote.AddressID,
		SourceQuoteIDs:  quote.SourceQuoteIDs,
		Items:           quote.Items,
		Currency:        quote.Currency,
		SubtotalCents:   quote.SubtotalCents,
		ShippingCents:   quote.ShippingCents,
		TaxCents:        quote.TaxCents,
		TotalCents:      quote.TotalCents,
	}
	raw, _ := json.Marshal(value)
	return raw
}

func nativeBuildID(value *NativeAssociation) *string {
	if value == nil {
		return nil
	}
	return &value.BuildID
}

func nativePlatform(value *NativeAssociation) *string {
	if value == nil {
		return nil
	}
	return &value.Platform
}

func nativeDeviceHash(value *NativeAssociation) *string {
	if value == nil {
		return nil
	}
	return &value.DeviceIDHash
}

func nativeIsPhysical(value *NativeAssociation) *bool {
	if value == nil {
		return nil
	}
	return &value.Physical
}

func lockSQLIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, route, key string) error {
	_, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, fmt.Sprintf("%d:%s:%s", userID, route, key))
	return err
}
