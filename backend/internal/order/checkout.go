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
)

type CheckoutItem struct {
	StoneID        int64
	Quantity       int
	UnitPriceCents int64
	Mode           InventoryMode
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
	ID               uuid.UUID
	UserID           int64
	CartID           uuid.UUID
	AddressID        uuid.UUID
	SourceQuoteIDs   []uuid.UUID
	Items            []CheckoutItem
	Currency         string
	SubtotalCents    int64
	ShippingCents    int64
	TaxCents         int64
	TotalCents       int64
	TaxCalculationID string
	TaxBreakdown     map[string]int64
	ExpiresAt        time.Time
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
	OrderID      uuid.UUID
	ClientSecret string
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
	BuildID      string
	Platform     string
	DeviceIDHash string
	Physical     bool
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

type CheckoutService struct {
	mu                     sync.Mutex
	taxProvider            tax.Provider
	paymentProvider        PaymentIntentProvider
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
	if previous, ok := s.paymentIdempotency[key]; ok {
		s.mu.Unlock()
		if previous.hash != hash {
			return PaymentIntentResponse{}, ErrIdempotencyConflict
		}
		return previous.value.(PaymentIntentResponse), nil
	}
	quote, ok := s.quotes[request.QuoteID]
	s.mu.Unlock()
	if !ok || quote.UserID != request.UserID || quote.CartID != request.CartID || quote.AddressID != request.AddressID {
		return PaymentIntentResponse{}, ErrQuoteMismatch
	}
	if !s.now().Before(quote.ExpiresAt) {
		return PaymentIntentResponse{}, ErrQuoteExpired
	}
	if request.Native != nil {
		if err := ValidateNativeAssociation(Order{Native: request.Native}, request.Native); err != nil {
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

	s.mu.Lock()
	if s.failPaymentPersistence {
		s.failPaymentPersistence = false
		s.mu.Unlock()
		return PaymentIntentResponse{}, errors.New("payment persistence failed")
	}
	s.orders[orderID] = order
	response := PaymentIntentResponse{OrderID: orderID, ClientSecret: providerResult.ClientSecret}
	s.paymentIdempotency[key] = idempotencyValue{hash: hash, value: response}
	s.mu.Unlock()
	return response, nil
}

func (s *CheckoutService) FailNextPaymentIntentPersistence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failPaymentPersistence = true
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
	return &copy
}
