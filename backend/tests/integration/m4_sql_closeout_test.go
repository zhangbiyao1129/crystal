package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/fulfillment"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/payment"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/tax"
)

type m4TestEnv struct {
	container string
	pool      *pgxpool.Pool
}

type m4Fixture struct {
	userID        int64
	userPublicID  uuid.UUID
	stoneID       int64
	stonePublicID uuid.UUID
}

func newM4TestEnv(t *testing.T) *m4TestEnv {
	t.Helper()
	container := fmt.Sprintf("aura-m4-sql-%d", time.Now().UnixNano())
	if output, err := schemaRun("docker", "run", "-d", "--rm", "--name", container,
		"-p", "127.0.0.1::5432",
		"-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura",
		"postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start PostgreSQL: %v: %s", err, output)
	}
	t.Cleanup(func() { _, _ = schemaRun("docker", "rm", "-f", container) })
	schemaWaitForPostgres(t, container)

	root := repoRootFromTest()
	for _, name := range []string{
		"000001_identity.sql",
		"000002_catalog.sql",
		"000003_checkout.sql",
		"000004_assets_notifications.sql",
		"000005_native_acceptance.sql",
	} {
		migration, err := os.ReadFile(filepath.Join(root, "backend", "db", "migrations", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if output, err := schemaRunInput(migration, "docker", "exec", "-i", container,
			"psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
			t.Fatalf("apply %s: %v: %s", name, err, output)
		}
	}

	portOutput, err := schemaRun("docker", "port", container, "5432/tcp")
	if err != nil {
		t.Fatalf("get PostgreSQL port: %v: %s", err, portOutput)
	}
	portText := strings.TrimSpace(string(portOutput))
	portText = portText[strings.LastIndex(portText, ":")+1:]
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("parse PostgreSQL port %q: %v", portText, err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, fmt.Sprintf("postgres://aura:aura@127.0.0.1:%d/aura?sslmode=disable", port))
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping PostgreSQL: %v", err)
	}
	return &m4TestEnv{container: container, pool: pool}
}

func seedM4Fixture(t *testing.T, pool *pgxpool.Pool, onHand int) m4Fixture {
	t.Helper()
	ctx := context.Background()
	userPublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	filePublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd")
	stonePublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe")
	var userID, stoneID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (public_id, clerk_user_id)
		VALUES ($1, 'm4-sql-user')
		RETURNING id
	`, userPublicID).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO uploaded_files (
			public_id, user_id, object_key, content_type, content_length, sha256,
			status, expires_at, uploaded_at
		) VALUES ($1, $2, 'm4-sql-image', 'image/png', 10, repeat('a', 64),
		          'uploaded', now() + interval '1 hour', now())
	`, filePublicID, userID); err != nil {
		t.Fatalf("seed uploaded file: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO stones (public_id, sku, name, inventory_mode, image_file_id)
		VALUES ($1, 'm4-sql-stone', 'M4 SQL Stone', 'finite',
		        (SELECT id FROM uploaded_files WHERE public_id = $2))
		RETURNING id
	`, stonePublicID, filePublicID).Scan(&stoneID); err != nil {
		t.Fatalf("seed stone: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory (stone_id, on_hand) VALUES ($1, $2)`, stoneID, onHand); err != nil {
		t.Fatalf("seed inventory: %v", err)
	}
	return m4Fixture{
		userID: userID, userPublicID: userPublicID,
		stoneID: stoneID, stonePublicID: stonePublicID,
	}
}

func insertM4Order(t *testing.T, pool *pgxpool.Pool, fixture m4Fixture, status string, totalCents int64) (int64, uuid.UUID) {
	t.Helper()
	publicID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate order public ID: %v", err)
	}
	var orderID int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO orders (
			public_id, user_id, status, currency, subtotal_cents, shipping_cents,
			tax_cents, total_cents, address_snapshot, quote_snapshot,
			stripe_tax_calculation_id, tax_breakdown
		)
		VALUES ($1, $2, $3, 'USD', $4, 0, 0, $4, '{}'::jsonb, '{}'::jsonb,
		        'm4-tax-calculation', '{}'::jsonb)
		RETURNING id
	`, publicID, fixture.userID, status, totalCents).Scan(&orderID); err != nil {
		t.Fatalf("seed order %s: %v", status, err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO order_items (order_id, stone_id, inventory_mode, stone_snapshot, quantity, unit_price_cents)
		VALUES ($1, $2, 'finite', jsonb_build_object('stone_id', $2::bigint), 1, $3)
	`, orderID, fixture.stoneID, totalCents); err != nil {
		t.Fatalf("seed order item: %v", err)
	}
	return orderID, publicID
}

func TestM4SQLInventoryExpiryAndFulfillment(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	pendingOrderID, _ := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
	expiresAt := time.Now().Add(30 * time.Minute)
	reservations, err := order.NewSQLInventoryRepository(env.pool).Reserve(context.Background(), pendingOrderID, []order.ReservationLine{{
		StoneID: fixture.stoneID, Quantity: 2, Mode: order.InventoryFinite,
	}}, expiresAt)
	if err != nil {
		t.Fatalf("reserve inventory: %v", err)
	}
	if len(reservations) != 1 || reservations[0].Status != order.ReservationActive {
		t.Fatalf("reservations = %+v, want one active reservation", reservations)
	}
	if got := queryM4Int(t, env.pool, "SELECT reserved FROM inventory WHERE stone_id = $1", fixture.stoneID); got != 2 {
		t.Fatalf("reserved inventory = %d, want 2", got)
	}

	if _, err := env.pool.Exec(context.Background(), `
		UPDATE inventory_reservations SET expires_at = now() - interval '1 minute'
		WHERE order_id = $1
	`, pendingOrderID); err != nil {
		t.Fatalf("expire reservation: %v", err)
	}
	released, err := order.RunSQLExpiryOnce(context.Background(), env.pool)
	if err != nil {
		t.Fatalf("run SQL expiry: %v", err)
	}
	if released != 1 {
		t.Fatalf("released reservations = %d, want 1", released)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM inventory_reservations WHERE order_id = $1", pendingOrderID); got != "expired" {
		t.Fatalf("reservation status = %q, want expired", got)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM orders WHERE id = $1", pendingOrderID); got != "cancelled" {
		t.Fatalf("order status = %q, want cancelled", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT reserved FROM inventory WHERE stone_id = $1", fixture.stoneID); got != 0 {
		t.Fatalf("reserved inventory after expiry = %d, want 0", got)
	}

	productionOrderID, productionOrderPublicID := insertM4Order(t, env.pool, fixture, "in_production", 100)
	shipment, err := fulfillment.NewSQLService(env.pool).CreateShipment(
		context.Background(),
		fulfillment.Actor{UserID: fixture.userID, Role: fulfillment.RoleAdmin},
		productionOrderPublicID.String(), "UPS", "1Z-M4-SQL",
	)
	if err != nil {
		t.Fatalf("create shipment: %v", err)
	}
	if shipment.OrderID != productionOrderPublicID.String() || shipment.TrackingNumber != "1Z-M4-SQL" {
		t.Fatalf("shipment = %+v, want persisted order and tracking", shipment)
	}
	loaded, err := fulfillment.NewSQLService(env.pool).GetShipment(context.Background(), fixture.userID, productionOrderPublicID.String())
	if err != nil {
		t.Fatalf("load shipment: %v", err)
	}
	if loaded.ID != shipment.ID {
		t.Fatalf("loaded shipment ID = %q, want %q", loaded.ID, shipment.ID)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM orders WHERE id = $1", productionOrderID); got != "shipped" {
		t.Fatalf("production order status = %q, want shipped", got)
	}
}

func TestM4SQLConcurrentInventoryAndCheckoutIdempotency(t *testing.T) {
	t.Run("inventory reservation", func(t *testing.T) {
		env := newM4TestEnv(t)
		fixture := seedM4Fixture(t, env.pool, 1)
		firstOrderID, _ := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
		secondOrderID, _ := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
		start := make(chan struct{})
		results := make(chan error, 2)
		var group sync.WaitGroup
		for _, orderID := range []int64{firstOrderID, secondOrderID} {
			group.Add(1)
			go func(orderID int64) {
				defer group.Done()
				<-start
				_, err := order.NewSQLInventoryRepository(env.pool).Reserve(context.Background(), orderID, []order.ReservationLine{{
					StoneID: fixture.stoneID, Quantity: 1, Mode: order.InventoryFinite,
				}}, time.Now().Add(30*time.Minute))
				results <- err
			}(orderID)
		}
		close(start)
		group.Wait()
		close(results)
		successes, unavailable := 0, 0
		for err := range results {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, order.ErrInventoryUnavailable):
				unavailable++
			default:
				t.Fatalf("concurrent reservation error = %v", err)
			}
		}
		if successes != 1 || unavailable != 1 {
			t.Fatalf("concurrent reservations successes=%d unavailable=%d, want 1/1", successes, unavailable)
		}
		if got := queryM4Int(t, env.pool, "SELECT reserved FROM inventory WHERE stone_id = $1", fixture.stoneID); got != 1 {
			t.Fatalf("concurrent reserved inventory = %d, want 1", got)
		}
	})

	t.Run("checkout idempotency", func(t *testing.T) {
		env := newM4TestEnv(t)
		fixture := seedM4Fixture(t, env.pool, 10)
		cartID, addressID, _, _ := insertM4CheckoutQuote(t, env.pool, fixture)
		paymentProvider := &m4PaymentProvider{}
		service := order.NewSQLCheckoutService(env.pool, tax.NewFakeProvider(25, "m4-tax-concurrent"), paymentProvider, time.Now)
		quoteRequest := order.CheckoutQuoteRequest{
			UserID: fixture.userID, CartID: cartID, AddressID: addressID,
			IdempotencyKey: "m4-concurrent-quote-key",
		}
		start := make(chan struct{})
		quotes := make(chan order.CheckoutQuote, 2)
		quoteErrors := make(chan error, 2)
		var group sync.WaitGroup
		for range 2 {
			group.Add(1)
			go func() {
				defer group.Done()
				<-start
				value, err := service.RepriceCheckout(context.Background(), quoteRequest)
				quotes <- value
				quoteErrors <- err
			}()
		}
		close(start)
		group.Wait()
		close(quotes)
		close(quoteErrors)
		var quoteID uuid.UUID
		for err := range quoteErrors {
			if err != nil {
				t.Fatalf("concurrent checkout quote error = %v", err)
			}
		}
		for value := range quotes {
			if quoteID == uuid.Nil {
				quoteID = value.ID
			} else if value.ID != quoteID {
				t.Fatalf("concurrent quote IDs differ: %s and %s", quoteID, value.ID)
			}
		}

		paymentRequest := order.PaymentIntentRequest{
			UserID: fixture.userID, CartID: cartID, AddressID: addressID,
			QuoteID: quoteID, IdempotencyKey: "m4-concurrent-payment-key",
		}
		start = make(chan struct{})
		payments := make(chan order.PaymentIntentResponse, 2)
		paymentErrors := make(chan error, 2)
		for range 2 {
			group.Add(1)
			go func() {
				defer group.Done()
				<-start
				value, err := service.CreatePaymentIntent(context.Background(), paymentRequest)
				payments <- value
				paymentErrors <- err
			}()
		}
		close(start)
		group.Wait()
		close(payments)
		close(paymentErrors)
		var payment order.PaymentIntentResponse
		for err := range paymentErrors {
			if err != nil {
				t.Fatalf("concurrent payment intent error = %v", err)
			}
		}
		for value := range payments {
			if payment.OrderID == uuid.Nil {
				payment = value
			} else if value != payment {
				t.Fatalf("concurrent payment responses differ: %+v and %+v", payment, value)
			}
		}
		if paymentProvider.Calls() != 1 {
			t.Fatalf("concurrent provider calls = %d, want 1", paymentProvider.Calls())
		}
		if got := queryM4Int(t, env.pool, "SELECT count(*) FROM orders"); got != 1 {
			t.Fatalf("concurrent orders = %d, want 1", got)
		}
		if got := queryM4Int(t, env.pool, "SELECT count(*) FROM payment_attempts"); got != 1 {
			t.Fatalf("concurrent payment attempts = %d, want 1", got)
		}
	})
}

func queryM4Int(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var value int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("query int: %v", err)
	}
	return value
}

func queryM4String(t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	var value string
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("query string: %v", err)
	}
	return value
}

type m4AttestationVerifier struct{}

func (m4AttestationVerifier) Verify(context.Context, nativeattestation.Challenge, string) error {
	return nil
}

func insertM4CheckoutQuote(t *testing.T, pool *pgxpool.Pool, fixture m4Fixture) (uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	cartID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate cart ID: %v", err)
	}
	addressID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate address ID: %v", err)
	}
	quoteID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate quote ID: %v", err)
	}
	checkoutQuoteID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate checkout quote ID: %v", err)
	}
	designID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate design ID: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO carts (public_id, user_id) VALUES ($1, $2)
	`, cartID, fixture.userID); err != nil {
		t.Fatalf("seed cart: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO shipping_addresses (
			public_id, user_id, recipient_name, line1, city, state, postal_code, country, phone
		) VALUES ($1, $2, 'M4 User', '1 Test Way', 'Austin', 'TX', '78701', 'US', '5125550100')
	`, addressID, fixture.userID); err != nil {
		t.Fatalf("seed shipping address: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO designs (public_id, user_id, bead_size_mm, wrist_cm)
		VALUES ($1, $2, 8, 18)
	`, designID, fixture.userID); err != nil {
		t.Fatalf("seed design: %v", err)
	}
	itemSnapshot, err := json.Marshal([]map[string]any{{
		"stone_id": fixture.stonePublicID, "position": 1, "bead_count": 1, "unit_price_cents": 100,
	}})
	if err != nil {
		t.Fatalf("marshal quote snapshot: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO quotes (
			public_id, kind, design_id, currency, source_quote_public_ids,
			item_snapshot, subtotal_cents, shipping_cents, tax_cents, total_cents, expires_at
		)
		VALUES ($1, 'design', (SELECT id FROM designs WHERE public_id = $2),
		        'USD', '{}', $3, 100, 0, 0, 100, now() + interval '15 minutes')
	`, quoteID, designID, itemSnapshot); err != nil {
		t.Fatalf("seed design quote: %v", err)
	}
	cartItemID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("generate cart item ID: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO cart_items (public_id, cart_id, quote_id)
		VALUES ($1, (SELECT id FROM carts WHERE public_id = $2),
		        (SELECT id FROM quotes WHERE public_id = $3))
	`, cartItemID, cartID, quoteID); err != nil {
		t.Fatalf("seed cart item: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO quotes (
			public_id, kind, cart_public_id, shipping_address_public_id,
			cart_snapshot_hash, source_quote_public_ids, item_snapshot, address_snapshot,
			currency, tax_breakdown, stripe_tax_calculation_id,
			subtotal_cents, shipping_cents, tax_cents, total_cents, expires_at
		)
		VALUES ($1, 'checkout', $2, $3, decode(repeat('b', 64), 'hex'), ARRAY[$4]::uuid[],
		        $5, '{}'::jsonb, 'USD', '{}'::jsonb, 'm4-seeded-checkout-tax',
		        100, 500, 25, 625, now() + interval '30 minutes')
	`, checkoutQuoteID, cartID, addressID, quoteID, itemSnapshot); err != nil {
		t.Fatalf("seed checkout quote: %v", err)
	}
	return cartID, addressID, quoteID, checkoutQuoteID
}

func TestM4SQLNativeAttestationLifecycle(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	now := time.Now().UTC()
	current := now
	binding := nativeattestation.Binding{
		UserID: fixture.userID, BuildID: "m4-build", Platform: "ios",
		DeviceIDHash: strings.Repeat("a", 64), Physical: true,
	}
	service := nativeattestation.NewSQLService(env.pool, m4AttestationVerifier{}, func() time.Time {
		return current
	})
	first, err := service.IssueChallenge(context.Background(), binding)
	if err != nil {
		t.Fatalf("issue first challenge: %v", err)
	}
	current = current.Add(time.Minute)
	second, err := service.IssueChallenge(context.Background(), binding)
	if err != nil {
		t.Fatalf("issue second challenge: %v", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM native_attestations WHERE closed_at IS NULL"); got != 1 {
		t.Fatalf("open challenge count = %d, want 1", got)
	}
	token, err := service.Verify(context.Background(), second.ID, binding, "m4-proof")
	if err != nil {
		t.Fatalf("verify challenge: %v", err)
	}
	if _, err := service.Verify(context.Background(), second.ID, binding, "m4-proof"); !errors.Is(err, nativeattestation.ErrInvalidState) {
		t.Fatalf("replayed verify error = %v, want ErrInvalidState", err)
	}
	_, _, _, quoteID := insertM4CheckoutQuote(t, env.pool, fixture)
	tx, err := env.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin attestation consume transaction: %v", err)
	}
	if err := service.ConsumeTx(context.Background(), tx, token.Value, binding, quoteID); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("consume attestation token: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit attestation consume: %v", err)
	}
	tx, err = env.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin replay consume transaction: %v", err)
	}
	err = service.ConsumeTx(context.Background(), tx, token.Value, binding, quoteID)
	_ = tx.Rollback(context.Background())
	if !errors.Is(err, nativeattestation.ErrAlreadyConsumed) {
		t.Fatalf("replayed consume error = %v, want ErrAlreadyConsumed", err)
	}
	current = now.Add(10 * time.Minute)
	expired, err := service.IssueChallenge(context.Background(), nativeattestation.Binding{
		UserID: fixture.userID, BuildID: "m4-build", Platform: "android",
		DeviceIDHash: strings.Repeat("b", 64), Physical: true,
	})
	if err != nil {
		t.Fatalf("issue expiring challenge: %v", err)
	}
	current = current.Add(6 * time.Minute)
	if _, err := service.Verify(context.Background(), expired.ID, expired.Binding, "m4-proof"); !errors.Is(err, nativeattestation.ErrExpired) {
		t.Fatalf("expired challenge error = %v, want ErrExpired", err)
	}
	var consumedAt *time.Time
	var storedQuoteID *uuid.UUID
	if err := env.pool.QueryRow(context.Background(), `
		SELECT consumed_at, checkout_quote_public_id
		FROM native_attestations
		WHERE public_id = $1
	`, second.ID).Scan(&consumedAt, &storedQuoteID); err != nil {
		t.Fatalf("read attestation state: %v", err)
	}
	if consumedAt == nil || storedQuoteID == nil || *storedQuoteID != quoteID {
		t.Fatalf("attestation state consumed_at=%v quote=%v, want consumed and bound", consumedAt, storedQuoteID)
	}
	if first.ID == second.ID {
		t.Fatalf("challenge IDs must differ")
	}
}

type m4PaymentProvider struct {
	mu    sync.Mutex
	calls int
}

func (p *m4PaymentProvider) Create(context.Context, string, int64) (order.PaymentIntentResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return order.PaymentIntentResult{ProviderID: "pi_m4_fake", ClientSecret: "secret_m4_fake", AmountCents: 100}, nil
}

func (p *m4PaymentProvider) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func TestM4SQLCheckoutIdempotencyAndRepriceBoundary(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	cartID, addressID, _, _ := insertM4CheckoutQuote(t, env.pool, fixture)
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
		VALUES ($1, 'USD', 900, now())
	`, fixture.stoneID); err != nil {
		t.Fatalf("reprice current stone price: %v", err)
	}
	paymentProvider := &m4PaymentProvider{}
	service := order.NewSQLCheckoutService(env.pool, tax.NewFakeProvider(25, "m4-tax"), paymentProvider, time.Now)
	quoteRequest := order.CheckoutQuoteRequest{
		UserID: fixture.userID, CartID: cartID, AddressID: addressID, IdempotencyKey: "m4-checkout-quote-key",
	}
	firstQuote, err := service.RepriceCheckout(context.Background(), quoteRequest)
	if err != nil {
		t.Fatalf("reprice checkout: %v", err)
	}
	secondQuote, err := service.RepriceCheckout(context.Background(), quoteRequest)
	if err != nil {
		t.Fatalf("replay checkout quote: %v", err)
	}
	if firstQuote.ID != secondQuote.ID || firstQuote.SubtotalCents != 100 || firstQuote.TotalCents != 625 {
		t.Fatalf("quote replay first=%+v second=%+v", firstQuote, secondQuote)
	}
	conflictRequest := quoteRequest
	conflictRequest.AddressID, err = uuid.NewV7()
	if err != nil {
		t.Fatalf("generate conflict address ID: %v", err)
	}
	if _, err := service.RepriceCheckout(context.Background(), conflictRequest); !errors.Is(err, order.ErrIdempotencyConflict) {
		t.Fatalf("quote idempotency conflict error = %v, want ErrIdempotencyConflict", err)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*)
		FROM idempotency_records
		WHERE user_id = $1 AND route = '/checkout/quote' AND idempotency_key = $2
	`, fixture.userID, quoteRequest.IdempotencyKey); got != 1 {
		t.Fatalf("checkout quote idempotency rows = %d, want 1", got)
	}

	paymentRequest := order.PaymentIntentRequest{
		UserID: fixture.userID, CartID: cartID, AddressID: addressID,
		QuoteID: firstQuote.ID, IdempotencyKey: "m4-payment-intent-key",
	}
	attestationNow := time.Now().UTC()
	attestationBinding := nativeattestation.Binding{
		UserID: fixture.userID, BuildID: "m4-checkout-build", Platform: "ios",
		DeviceIDHash: strings.Repeat("c", 64), Physical: true,
	}
	attestationService := nativeattestation.NewSQLService(env.pool, m4AttestationVerifier{}, func() time.Time {
		return attestationNow
	})
	challenge, err := attestationService.IssueChallenge(context.Background(), attestationBinding)
	if err != nil {
		t.Fatalf("issue checkout attestation challenge: %v", err)
	}
	attestationNow = attestationNow.Add(time.Second)
	token, err := attestationService.Verify(context.Background(), challenge.ID, attestationBinding, "m4-checkout-proof")
	if err != nil {
		t.Fatalf("verify checkout attestation challenge: %v", err)
	}
	service.SetNativeAttestationTxConsumer(func(ctx context.Context, tx pgx.Tx, value string, binding order.NativeAssociation, quoteID uuid.UUID) error {
		return attestationService.ConsumeTx(ctx, tx, value, nativeattestation.Binding{
			UserID: binding.UserID, BuildID: binding.BuildID, Platform: binding.Platform,
			DeviceIDHash: binding.DeviceIDHash, Physical: binding.Physical,
		}, quoteID)
	})
	paymentRequest.Native = &order.NativeAssociation{
		UserID: fixture.userID, BuildID: attestationBinding.BuildID, Platform: attestationBinding.Platform,
		DeviceIDHash: attestationBinding.DeviceIDHash, Physical: true, AttestationToken: token.Value,
	}
	firstPayment, err := service.CreatePaymentIntent(context.Background(), paymentRequest)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	secondPayment, err := service.CreatePaymentIntent(context.Background(), paymentRequest)
	if err != nil {
		t.Fatalf("replay payment intent: %v", err)
	}
	if firstPayment != secondPayment || paymentProvider.Calls() != 1 {
		t.Fatalf("payment replay first=%+v second=%+v provider_calls=%d", firstPayment, secondPayment, paymentProvider.Calls())
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM orders"); got != 1 {
		t.Fatalf("order rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT reserved FROM inventory WHERE stone_id = $1", fixture.stoneID); got != 1 {
		t.Fatalf("reserved inventory = %d, want 1", got)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM payment_attempts LIMIT 1"); got != "requires_payment" {
		t.Fatalf("payment attempt status = %q, want requires_payment", got)
	}
	var nativeBuild, nativePlatform, nativeDevice string
	var nativePhysical bool
	if err := env.pool.QueryRow(context.Background(), `
		SELECT native_build_id, native_platform, native_device_id_hash, native_is_physical
		FROM orders WHERE public_id = $1
	`, firstPayment.OrderID).Scan(&nativeBuild, &nativePlatform, &nativeDevice, &nativePhysical); err != nil {
		t.Fatalf("read native order association: %v", err)
	}
	if nativeBuild != attestationBinding.BuildID || nativePlatform != attestationBinding.Platform ||
		strings.TrimSpace(nativeDevice) != attestationBinding.DeviceIDHash || !nativePhysical {
		t.Fatalf("native order association = %q/%q/%q/%t, want checkout binding", nativeBuild, nativePlatform, nativeDevice, nativePhysical)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM native_attestations WHERE consumed_at IS NOT NULL AND checkout_quote_public_id = $1", firstQuote.ID); got != 1 {
		t.Fatalf("consumed checkout attestation rows = %d, want 1", got)
	}
}

type m4RefundProvider struct {
	results map[string]payment.RefundProviderResult
}

func (p m4RefundProvider) ReconcileRefund(_ context.Context, providerKey string, _ int64) (payment.RefundProviderResult, error) {
	result, ok := p.results[providerKey]
	if !ok {
		return payment.RefundProviderResult{Status: payment.ProviderUnknown}, nil
	}
	return result, nil
}

func insertM4PaymentAttempt(t *testing.T, pool *pgxpool.Pool, orderID int64, intentID string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO payment_attempts (order_id, provider_idempotency_key, stripe_payment_intent_id, status)
		VALUES ($1, $2, $3, 'requires_payment')
	`, orderID, "m4-provider-key-"+intentID, intentID)
	if err != nil {
		t.Fatalf("seed payment attempt: %v", err)
	}
}

func insertM4Reservation(t *testing.T, pool *pgxpool.Pool, orderID, stoneID int64, quantity int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		UPDATE inventory SET reserved = reserved + $2 WHERE stone_id = $1
	`, stoneID, quantity); err != nil {
		t.Fatalf("seed reserved inventory: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO inventory_reservations (order_id, stone_id, quantity, expires_at)
		VALUES ($1, $2, $3, now() + interval '30 minutes')
	`, orderID, stoneID, quantity); err != nil {
		t.Fatalf("seed inventory reservation: %v", err)
	}
}

func createM4Refund(t *testing.T, pool *pgxpool.Pool, fixture m4Fixture, totalCents int64, key, reason string) payment.Refund {
	t.Helper()
	_, orderPublicID := insertM4Order(t, pool, fixture, "paid", totalCents)
	refund, err := payment.NewSQLRefundService(pool).CreateRefund(context.Background(), payment.RefundRequest{
		ActorUserID: fixture.userID, ActorRole: "admin", OrderID: orderPublicID.String(),
		Reason: reason, IdempotencyKey: key, RestoreInventory: true, RestoreInventorySet: true,
	})
	if err != nil {
		t.Fatalf("create refund: %v", err)
	}
	return refund
}

func TestM4SQLWebhookAndRefundLifecycle(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	pendingOrderID, pendingOrderPublicID := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
	insertM4PaymentAttempt(t, env.pool, pendingOrderID, "pi_m4_success")
	insertM4Reservation(t, env.pool, pendingOrderID, fixture.stoneID, 1)
	webhooks := payment.NewSQLWebhookService(env.pool)
	success := payment.Event{
		ID: "evt_m4_success", Type: payment.EventSucceeded, OrderID: pendingOrderPublicID.String(),
		PaymentIntentID: "pi_m4_success", RawPayload: []byte(`{"type":"payment_intent.succeeded"}`),
	}
	if err := webhooks.Process(context.Background(), success); err != nil {
		t.Fatalf("process payment success: %v", err)
	}
	if err := webhooks.Process(context.Background(), success); err != nil {
		t.Fatalf("replay payment success: %v", err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM orders WHERE id = $1", pendingOrderID); got != "paid" {
		t.Fatalf("successful order status = %q, want paid", got)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM inventory_reservations WHERE order_id = $1", pendingOrderID); got != "consumed" {
		t.Fatalf("successful reservation status = %q, want consumed", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT reserved FROM inventory WHERE stone_id = $1", fixture.stoneID); got != 0 {
		t.Fatalf("reserved inventory after payment = %d, want 0", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM webhook_events WHERE provider_event_id = 'evt_m4_success' AND processed_at IS NOT NULL"); got != 1 {
		t.Fatalf("processed webhook rows = %d, want 1", got)
	}

	cancelledOrderID, cancelledOrderPublicID := insertM4Order(t, env.pool, fixture, "pending_payment", 100)
	insertM4PaymentAttempt(t, env.pool, cancelledOrderID, "pi_m4_cancel")
	insertM4Reservation(t, env.pool, cancelledOrderID, fixture.stoneID, 1)
	if err := webhooks.Process(context.Background(), payment.Event{
		ID: "evt_m4_cancel", Type: payment.EventCanceled, OrderID: cancelledOrderPublicID.String(),
		PaymentIntentID: "pi_m4_cancel", RawPayload: []byte(`{"type":"payment_intent.canceled"}`),
	}); err != nil {
		t.Fatalf("process payment cancellation: %v", err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM orders WHERE id = $1", cancelledOrderID); got != "cancelled" {
		t.Fatalf("cancelled order status = %q, want cancelled", got)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM inventory_reservations WHERE order_id = $1", cancelledOrderID); got != "released" {
		t.Fatalf("cancelled reservation status = %q, want released", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT reserved FROM inventory WHERE stone_id = $1", fixture.stoneID); got != 0 {
		t.Fatalf("reserved inventory after cancellation = %d, want 0", got)
	}

	failedRefund := createM4Refund(t, env.pool, fixture, 100, "m4-refund-failed-key", "failed refund")
	replayed, err := payment.NewSQLRefundService(env.pool).CreateRefund(context.Background(), payment.RefundRequest{
		ActorUserID: fixture.userID, ActorRole: "admin", OrderID: failedRefund.OrderID,
		Reason: "failed refund", IdempotencyKey: "m4-refund-failed-key",
		RestoreInventory: true, RestoreInventorySet: true,
	})
	if err != nil || replayed.ID != failedRefund.ID {
		t.Fatalf("refund replay = %+v err=%v, want same refund", replayed, err)
	}
	if _, err := payment.NewSQLRefundService(env.pool).CreateRefund(context.Background(), payment.RefundRequest{
		ActorUserID: fixture.userID, ActorRole: "admin", OrderID: failedRefund.OrderID,
		Reason: "changed reason", IdempotencyKey: "m4-refund-failed-key",
		RestoreInventory: true, RestoreInventorySet: true,
	}); !errors.Is(err, payment.ErrRefundIdempotencyConflict) {
		t.Fatalf("refund conflict error = %v, want ErrRefundIdempotencyConflict", err)
	}
	failedCount, err := payment.RunSQLRefundReconciliationOnce(context.Background(), env.pool, m4RefundProvider{
		results: map[string]payment.RefundProviderResult{
			failedRefund.ProviderIdempotencyKey: {Status: payment.ProviderFailed, ErrorCode: "card_declined"},
		},
	})
	if err != nil || failedCount != 1 {
		t.Fatalf("failed refund reconciliation count=%d err=%v, want 1/nil", failedCount, err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM refunds WHERE public_id = $1", failedRefund.ID); got != "failed" {
		t.Fatalf("failed refund status = %q, want failed", got)
	}
	if got := queryM4String(t, env.pool, "SELECT last_provider_error_code FROM refunds WHERE public_id = $1", failedRefund.ID); got != "card_declined" {
		t.Fatalf("failed refund provider error = %q, want card_declined", got)
	}

	successRefund := createM4Refund(t, env.pool, fixture, 100, "m4-refund-success-key", "successful refund")
	successBeforeRestore := queryM4Int(t, env.pool, "SELECT on_hand FROM inventory WHERE stone_id = $1", fixture.stoneID)
	successCount, err := payment.RunSQLRefundReconciliationOnce(context.Background(), env.pool, m4RefundProvider{
		results: map[string]payment.RefundProviderResult{
			successRefund.ProviderIdempotencyKey: {
				Status: payment.ProviderSucceeded, StripeRefundID: "re_m4_success", StripeTaxRefundTransactionID: "tax_re_m4",
			},
		},
	})
	if err != nil || successCount != 1 {
		t.Fatalf("successful refund reconciliation count=%d err=%v, want 1/nil", successCount, err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM refunds WHERE public_id = $1", successRefund.ID); got != "succeeded" {
		t.Fatalf("successful refund status = %q, want succeeded", got)
	}
	if got := queryM4String(t, env.pool, "SELECT stripe_refund_id FROM refunds WHERE public_id = $1", successRefund.ID); got != "re_m4_success" {
		t.Fatalf("successful refund provider ID = %q, want re_m4_success", got)
	}
	if got := queryM4String(t, env.pool, "SELECT stripe_tax_refund_transaction_id FROM refunds WHERE public_id = $1", successRefund.ID); got != "tax_re_m4" {
		t.Fatalf("successful refund tax ID = %q, want tax_re_m4", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT on_hand FROM inventory WHERE stone_id = $1", fixture.stoneID); got != successBeforeRestore+1 {
		t.Fatalf("inventory after successful reconciliation = %d, want %d", got, successBeforeRestore+1)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE topic = 'refund.succeeded'"); got != 1 {
		t.Fatalf("refund success outbox rows = %d, want 1", got)
	}

	unknownRefund := createM4Refund(t, env.pool, fixture, 100, "m4-refund-unknown-key", "unknown refund")
	unknownCount, err := payment.RunSQLRefundReconciliationOnce(context.Background(), env.pool, m4RefundProvider{})
	if err != nil || unknownCount != 0 {
		t.Fatalf("unknown refund reconciliation count=%d err=%v, want 0/nil", unknownCount, err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM refunds WHERE public_id = $1", unknownRefund.ID); got != "submitted" {
		t.Fatalf("unknown refund status = %q, want submitted", got)
	}

	webhookRefund := createM4Refund(t, env.pool, fixture, 100, "m4-refund-webhook-key", "webhook refund")
	beforeRestore := queryM4Int(t, env.pool, "SELECT on_hand FROM inventory WHERE stone_id = $1", fixture.stoneID)
	refundEvent := payment.Event{
		ID: "evt_m4_refund", Type: payment.EventRefundSucceeded, RefundID: webhookRefund.ID,
		StripeRefundID: "re_m4_webhook", RawPayload: []byte(`{"type":"refund.succeeded"}`),
	}
	if err := webhooks.Process(context.Background(), refundEvent); err != nil {
		t.Fatalf("process refund webhook: %v", err)
	}
	if err := webhooks.Process(context.Background(), refundEvent); err != nil {
		t.Fatalf("replay refund webhook: %v", err)
	}
	afterFirstWebhook := queryM4Int(t, env.pool, "SELECT on_hand FROM inventory WHERE stone_id = $1", fixture.stoneID)
	if err := webhooks.Process(context.Background(), payment.Event{
		ID: "evt_m4_refund_other", Type: payment.EventRefundSucceeded, RefundID: webhookRefund.ID,
		StripeRefundID: "re_m4_webhook", RawPayload: []byte(`{"type":"refund.succeeded","duplicate":true}`),
	}); err != nil {
		t.Fatalf("process refund webhook with different event ID: %v", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT on_hand FROM inventory WHERE stone_id = $1", fixture.stoneID); got != beforeRestore+1 {
		t.Fatalf("inventory after refund webhook = %d, want %d", got, beforeRestore+1)
	}
	if afterFirstWebhook != beforeRestore+1 {
		t.Fatalf("inventory after first refund webhook = %d, want %d", afterFirstWebhook, beforeRestore+1)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM refunds WHERE public_id = $1", webhookRefund.ID); got != "succeeded" {
		t.Fatalf("webhook refund status = %q, want succeeded", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE topic = 'refund.succeeded'"); got != 2 {
		t.Fatalf("refund success outbox rows after reconciliation and webhook = %d, want 2", got)
	}
	if err := webhooks.Process(context.Background(), payment.Event{
		ID: "evt_m4_refund_late_failed", Type: payment.EventRefundFailed, RefundID: webhookRefund.ID,
		StripeRefundID: "re_m4_webhook", RawPayload: []byte(`{"type":"refund.failed","late":true}`),
	}); err != nil {
		t.Fatalf("process late refund failure webhook: %v", err)
	}
	if got := queryM4String(t, env.pool, "SELECT status::text FROM refunds WHERE public_id = $1", webhookRefund.ID); got != "succeeded" {
		t.Fatalf("webhook refund status after late failure = %q, want succeeded", got)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM outbox_jobs WHERE topic = 'refund.failed'"); got != 0 {
		t.Fatalf("refund failure outbox rows after late failure = %d, want 0", got)
	}
}
