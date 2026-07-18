package order

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/tax"
)

type fakePaymentIntentProvider struct {
	created      map[string]PaymentIntentResult
	calls        []string
	failNextCall bool
}

func (f *fakePaymentIntentProvider) Create(_ context.Context, key string, amountCents int64) (PaymentIntentResult, error) {
	f.calls = append(f.calls, key)
	if result, ok := f.created[key]; ok {
		return result, nil
	}
	if f.failNextCall {
		f.failNextCall = false
		return PaymentIntentResult{}, errors.New("provider unavailable")
	}
	result := PaymentIntentResult{
		ProviderID:   "pi_test_" + uuid.NewString(),
		ClientSecret: "secret_test",
		AmountCents:  amountCents,
	}
	f.created[key] = result
	return result, nil
}

func checkoutFixture(t *testing.T) (*CheckoutService, *fakePaymentIntentProvider, uuid.UUID, uuid.UUID) {
	t.Helper()
	taxProvider := tax.NewFakeProvider(125, "tax_calc_test")
	paymentProvider := &fakePaymentIntentProvider{created: make(map[string]PaymentIntentResult)}
	service := NewCheckoutService(taxProvider, paymentProvider, time.Now)
	cartID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	addressID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd")
	service.PutCart(CartSnapshot{
		ID:     cartID,
		UserID: 7,
		Items: []CheckoutItem{
			{StoneID: 101, Quantity: 2, UnitPriceCents: 1000, Mode: InventoryFinite},
			{StoneID: 202, Quantity: 1, UnitPriceCents: 500, Mode: InventoryUnlimited},
		},
	})
	service.PutAddress(ShippingAddress{
		PublicID:      addressID,
		UserID:        7,
		RecipientName: "AURA User",
		Line1:         "1 Main Street",
		City:          "Austin",
		State:         "TX",
		PostalCode:    "78701",
		Country:       "US",
		Phone:         "+1 512 555 0100",
	})
	return service, paymentProvider, cartID, addressID
}

func TestCheckoutQuoteAggregation(t *testing.T) {
	service, _, cartID, addressID := checkoutFixture(t)

	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID:         7,
		CartID:         cartID,
		AddressID:      addressID,
		IdempotencyKey: "checkout-key-000001",
	})
	if err != nil {
		t.Fatalf("reprice checkout: %v", err)
	}
	if quote.SubtotalCents != 2500 || quote.ShippingCents != 500 || quote.TaxCents != 125 || quote.TotalCents != 3125 {
		t.Fatalf("quote totals = %+v, want subtotal=2500 shipping=500 tax=125 total=3125", quote)
	}
	if quote.TaxCalculationID != "tax_calc_test" || len(quote.Items) != 2 {
		t.Fatalf("quote snapshot = %+v, want tax calculation and two items", quote)
	}
}

func TestCheckoutResponsesUseContractJSONFieldNames(t *testing.T) {
	quote := CheckoutQuote{
		ID:               uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"),
		UserID:           7,
		CartID:           uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd"),
		AddressID:        uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe"),
		CartSnapshotHash: "cart-hash",
		Currency:         "USD",
		TaxCalculationID: "tax-calc",
		TaxBreakdown:     map[string]int64{"state": 125},
	}
	payment := PaymentIntentResponse{
		OrderID:      quote.ID,
		ClientSecret: "client-secret",
	}

	quoteBody, err := json.Marshal(newCheckoutQuoteResponse(quote))
	if err != nil {
		t.Fatalf("marshal checkout quote: %v", err)
	}
	paymentBody, err := json.Marshal(payment)
	if err != nil {
		t.Fatalf("marshal payment intent: %v", err)
	}

	for _, field := range []string{`"id"`, `"kind":"checkout"`, `"checkout_quote_id"`, `"source_quote_ids"`, `"tax_calculation_id"`, `"tax_breakdown"`} {
		if !containsJSONField(quoteBody, field) {
			t.Fatalf("checkout quote JSON = %s, missing %s", quoteBody, field)
		}
	}
	for _, internalField := range []string{`"user_id"`, `"cart_id"`, `"shipping_address_id"`, `"cart_snapshot_hash"`, `"items"`} {
		if containsJSONField(quoteBody, internalField) {
			t.Fatalf("checkout quote JSON = %s, exposed internal field %s", quoteBody, internalField)
		}
	}
	for _, field := range []string{`"order_id"`, `"client_secret"`} {
		if !containsJSONField(paymentBody, field) {
			t.Fatalf("payment intent JSON = %s, missing %s", paymentBody, field)
		}
	}
}

func containsJSONField(body []byte, field string) bool {
	return bytes.Contains(body, []byte(field))
}

func TestCheckoutIdempotency(t *testing.T) {
	service, _, cartID, addressID := checkoutFixture(t)
	request := CheckoutQuoteRequest{UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-000002"}

	first, err := service.RepriceCheckout(context.Background(), request)
	if err != nil {
		t.Fatalf("first quote: %v", err)
	}
	second, err := service.RepriceCheckout(context.Background(), request)
	if err != nil {
		t.Fatalf("replayed quote: %v", err)
	}
	if first.ID != second.ID || first.TotalCents != second.TotalCents {
		t.Fatalf("replay = %+v, want exact quote %+v", second, first)
	}

	request.AddressID = uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe")
	if _, err := service.RepriceCheckout(context.Background(), request); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("different request error = %v, want ErrIdempotencyConflict", err)
	}
}

func TestPaymentIntentProviderIdempotencySurvivesDatabaseFailure(t *testing.T) {
	service, provider, cartID, addressID := checkoutFixture(t)
	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-000003",
	})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	service.FailNextPaymentIntentPersistence()
	request := PaymentIntentRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, QuoteID: quote.ID, IdempotencyKey: "payment-key-000001",
	}
	if _, err := service.CreatePaymentIntent(context.Background(), request); err == nil {
		t.Fatal("first payment intent unexpectedly persisted")
	}
	if _, err := service.CreatePaymentIntent(context.Background(), request); err != nil {
		t.Fatalf("retry payment intent: %v", err)
	}
	if len(provider.calls) != 2 || provider.calls[0] != provider.calls[1] {
		t.Fatalf("provider keys = %v, want same stable key on retry", provider.calls)
	}
}

func TestNativeAttestationIsConsumedBeforePaymentIntent(t *testing.T) {
	service, _, cartID, addressID := checkoutFixture(t)
	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-native-consume",
	})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	var consumedToken string
	service.SetNativeAttestationConsumer(func(_ context.Context, token string, association NativeAssociation) error {
		consumedToken = token
		if association.UserID != 7 {
			t.Fatalf("association user id = %d, want 7", association.UserID)
		}
		return nil
	})

	if _, err := service.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, QuoteID: quote.ID,
		IdempotencyKey: "payment-key-native-consume",
		Native: &NativeAssociation{
			UserID: 7, BuildID: "ios-build-1", Platform: "ios",
			DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Physical:     true, AttestationToken: "attestation-token-1",
		},
	}); err != nil {
		t.Fatalf("payment intent: %v", err)
	}
	if consumedToken != "attestation-token-1" {
		t.Fatalf("consumed token = %q, want attestation-token-1", consumedToken)
	}
}

func TestConcurrentPaymentIntentIdempotency(t *testing.T) {
	service, provider, cartID, addressID := checkoutFixture(t)
	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-000006",
	})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	request := PaymentIntentRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, QuoteID: quote.ID, IdempotencyKey: "payment-key-concurrent",
	}
	results := make(chan PaymentIntentResponse, 2)
	errorsFound := make(chan error, 2)
	var waitGroup sync.WaitGroup
	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			response, err := service.CreatePaymentIntent(context.Background(), request)
			results <- response
			errorsFound <- err
		}()
	}
	waitGroup.Wait()
	close(results)
	close(errorsFound)

	var responses []PaymentIntentResponse
	for response := range results {
		responses = append(responses, response)
	}
	for err := range errorsFound {
		if err != nil {
			t.Fatalf("concurrent payment intent: %v", err)
		}
	}
	if len(responses) != 2 || responses[0].OrderID != responses[1].OrderID {
		t.Fatalf("responses = %+v, want same order", responses)
	}
	if len(provider.calls) != 1 {
		t.Fatalf("provider calls = %d, want 1", len(provider.calls))
	}
}

func TestPaymentIntentRequiresMatchingCheckoutQuote(t *testing.T) {
	service, _, cartID, addressID := checkoutFixture(t)
	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-000004",
	})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	request := PaymentIntentRequest{
		UserID:         7,
		CartID:         uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe"),
		AddressID:      addressID,
		QuoteID:        quote.ID,
		IdempotencyKey: "payment-key-000002",
	}
	if _, err := service.CreatePaymentIntent(context.Background(), request); !errors.Is(err, ErrQuoteMismatch) {
		t.Fatalf("mismatch error = %v, want ErrQuoteMismatch", err)
	}
}

func TestPaymentIntentRejectsCartChangedAfterQuote(t *testing.T) {
	service, provider, cartID, addressID := checkoutFixture(t)
	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-cart-changed",
	})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}

	service.PutCart(CartSnapshot{
		ID:     cartID,
		UserID: 7,
		Items: []CheckoutItem{
			{StoneID: 101, Quantity: 3, UnitPriceCents: 1000, Mode: InventoryFinite},
			{StoneID: 202, Quantity: 1, UnitPriceCents: 500, Mode: InventoryUnlimited},
		},
	})

	_, err = service.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, QuoteID: quote.ID,
		IdempotencyKey: "payment-key-cart-changed",
	})
	if !errors.Is(err, ErrQuoteMismatch) {
		t.Fatalf("cart mutation error = %v, want ErrQuoteMismatch", err)
	}
	if len(provider.calls) != 0 {
		t.Fatalf("provider calls = %d, want 0 for stale quote", len(provider.calls))
	}
}

func TestTaxAmountMatchesOrder(t *testing.T) {
	service, _, cartID, addressID := checkoutFixture(t)
	quote, err := service.RepriceCheckout(context.Background(), CheckoutQuoteRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, IdempotencyKey: "checkout-key-000005",
	})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	intent, err := service.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		UserID: 7, CartID: cartID, AddressID: addressID, QuoteID: quote.ID, IdempotencyKey: "payment-key-000003",
	})
	if err != nil {
		t.Fatalf("payment intent: %v", err)
	}
	order, ok := service.Order(intent.OrderID)
	if !ok {
		t.Fatalf("order %s not found", intent.OrderID)
	}
	if order.TaxCents != quote.TaxCents || order.TotalCents != quote.TotalCents {
		t.Fatalf("order amounts = %+v, want quote amounts %+v", order, quote)
	}
}

func TestOrderNativeAssociationMismatchReturns403(t *testing.T) {
	order := Order{Native: &NativeAssociation{
		BuildID: "ios-build-1", Platform: "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}}
	request := NativeAssociation{
		BuildID: "ios-build-2", Platform: "ios",
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Physical:     true,
	}
	if err := ValidateNativeAssociation(order, &request); !errors.Is(err, ErrNativeAssociationForbidden) {
		t.Fatalf("association error = %v, want ErrNativeAssociationForbidden", err)
	}
}

func TestOrderListNativeAssociationFiltersBeforePagination(t *testing.T) {
	orders := []Order{
		{ID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"), Native: &NativeAssociation{BuildID: "ios-build-1", Platform: "ios", DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Physical: true}},
		{ID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd"), Native: &NativeAssociation{BuildID: "ios-build-2", Platform: "ios", DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Physical: true}},
	}
	filtered := FilterOrdersByNativeAssociation(orders, &NativeAssociation{
		BuildID: "ios-build-1", Platform: "ios", DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Physical: true,
	})
	if len(filtered) != 1 || filtered[0].ID != orders[0].ID {
		t.Fatalf("filtered orders = %+v, want only matching order", filtered)
	}
}
