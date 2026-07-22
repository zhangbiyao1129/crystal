package main

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/admin"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/cart"
	"github.com/zhangxiuzi/crystal/backend/internal/catalog"
	"github.com/zhangxiuzi/crystal/backend/internal/design"
	"github.com/zhangxiuzi/crystal/backend/internal/fulfillment"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/payment"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/observability"
	platformattestation "github.com/zhangxiuzi/crystal/backend/internal/platform/providers/attestation"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/storage"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/tax"
	"github.com/zhangxiuzi/crystal/backend/internal/quote"
)

func main() {
	address := os.Getenv("AURA_HTTP_ADDRESS")
	if address == "" {
		address = ":8080"
	}

	metrics := observability.NewRegistry()
	handler := httpx.NewRouter()
	var readiness httpx.ReadinessCheck = func(context.Context) error {
		return fmt.Errorf("database is not configured")
	}
	if databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); databaseURL != "" {
		ctx := context.Background()
		pool, err := pgxpool.New(ctx, databaseURL)
		if err != nil {
			log.Fatalf("database pool: %v", err)
		}
		if err := pool.Ping(ctx); err != nil {
			pool.Close()
			log.Fatalf("database ping: %v", err)
		}
		defer pool.Close()
		readiness = func(ctx context.Context) error {
			return pool.Ping(ctx)
		}

		publicKey, err := jwtPublicKeyFromEnv()
		if err != nil {
			pool.Close()
			log.Fatalf("JWT public key: %v", err)
		}
		handler = newM4RouterWithPool(pool, publicKey)
	}
	handler = metrics.Middleware(httpx.WithOperationalEndpoints(handler, readiness, metrics.Handler()))

	log.Printf("AURA API listening on %s", address)
	if err := http.ListenAndServe(address, handler); err != nil {
		log.Fatal(err)
	}
}

func newM3RouterWithPool(pool *pgxpool.Pool, publicKey *rsa.PublicKey) http.Handler {
	catalogService := catalog.NewService(catalog.NewSQLRepository(pool))
	designService := design.NewService(design.NewSQLRepository(pool))
	quoteService := quote.NewService(quote.NewSQLRepository(pool))
	cartService := cart.NewService(cart.NewSQLRepository(pool))

	var protectedMiddleware func(http.Handler) http.Handler
	if publicKey != nil {
		protectedMiddleware = auth.Middleware(auth.NewVerifier(publicKey), pool)
	}
	idempotencyMiddleware := httpx.IdempotencyMiddleware(
		httpx.NewSQLIdempotencyStore(pool),
		authenticatedUserID,
	)
	return newM3RouterWithServicesAndMiddlewareAndIdempotency(
		catalogService,
		designService,
		quoteService,
		cartService,
		protectedMiddleware,
		idempotencyMiddleware,
	)
}

func newM4RouterWithPool(pool *pgxpool.Pool, publicKey *rsa.PublicKey) http.Handler {
	catalogService := catalog.NewService(catalog.NewSQLRepository(pool))
	designService := design.NewService(design.NewSQLRepository(pool))
	quoteService := quote.NewService(quote.NewSQLRepository(pool))
	cartService := cart.NewService(cart.NewSQLRepository(pool))
	addressService := order.NewShippingAddressService(order.NewSQLShippingAddressRepository(pool))
	checkoutService := order.NewSQLCheckoutService(pool, tax.StripeAdapter{}, nil, nil)
	attestationService := nativeattestation.NewSQLService(pool, platformAttestationVerifier{}, nil)
	acceptanceService := notification.NewSQLNativeAcceptanceService(pool, platformAttestationVerifier{}, nil)
	uploadService := notification.NewSQLUploadService(pool, storage.R2Provider{
		PublicBaseURL: strings.TrimSpace(os.Getenv("AURA_R2_PUBLIC_BASE_URL")),
	}, nil)
	pushTokenService := notification.NewSQLDeviceTokenService(pool, nil)
	pushDeliveryService := notification.NewSQLPushDeliveryService(pool, acceptanceService, nil)
	adminService := admin.NewSQLService(pool)
	shippingAdminService := admin.NewSQLShippingService(pool)
	catalogAdminService := catalog.NewSQLAdminService(pool)
	orderQueryService := order.NewSQLOrderQueryService(pool)
	statusService := order.NewSQLAdminStatusService(pool)
	checkoutService.SetNativeAttestationTxConsumer(func(ctx context.Context, tx pgx.Tx, token string, association order.NativeAssociation, quoteID uuid.UUID) error {
		return attestationService.ConsumeTx(ctx, tx, token, nativeattestation.Binding{
			UserID:       association.UserID,
			BuildID:      association.BuildID,
			Platform:     association.Platform,
			DeviceIDHash: association.DeviceIDHash,
			Physical:     association.Physical,
		}, quoteID)
	})

	var protectedMiddleware func(http.Handler) http.Handler
	if publicKey != nil {
		protectedMiddleware = auth.Middleware(auth.NewVerifier(publicKey), pool)
	}
	idempotencyMiddleware := httpx.IdempotencyMiddleware(
		httpx.NewSQLIdempotencyStore(pool),
		authenticatedUserID,
	)
	extraRoutes := make([]httpx.RouterOption, 0, 14)
	extraRoutes = append(extraRoutes,
		protected(auth.CurrentUserRoute(), protectedMiddleware),
		protected(withMiddleware(fulfillment.Routes(fulfillment.NewSQLService(pool)), idempotencyMiddleware), protectedMiddleware),
		protected(payment.RefundRoutes(payment.NewSQLRefundService(pool)), protectedMiddleware),
		protected(withMiddleware(nativeattestation.Routes(attestationService), idempotencyMiddleware), protectedMiddleware),
		protected(withMiddleware(notification.UploadRoutes(uploadService), idempotencyMiddleware), protectedMiddleware),
		protected(withMiddleware(notification.PushTokenRoutes(pushTokenService), idempotencyMiddleware), protectedMiddleware),
		protected(withMiddleware(notification.NativeAcceptanceRoutes(acceptanceService), idempotencyMiddleware), protectedMiddleware),
		protected(withMiddleware(notification.PushDeliveryRoutes(pushDeliveryService), idempotencyMiddleware), protectedMiddleware),
		protected(order.OrderRoutes(orderQueryService), protectedMiddleware),
		protected(withMiddleware(withMiddleware(admin.Routes(adminService, adminService, adminService), idempotencyMiddleware), auth.RequireRole("admin")), protectedMiddleware),
		protected(withMiddleware(withMiddleware(admin.ShippingRoutes(shippingAdminService), idempotencyMiddleware), auth.RequireRole("admin")), protectedMiddleware),
		protected(withMiddleware(withMiddleware(catalog.AdminRoutes(catalogAdminService), idempotencyMiddleware), auth.RequireRole("admin")), protectedMiddleware),
		protected(withMiddleware(order.AdminOrderRoutes(orderQueryService), auth.RequireRole("admin")), protectedMiddleware),
		protected(withMiddleware(order.AdminStatusRoutes(statusService), idempotencyMiddleware), protectedMiddleware),
	)
	if webhookSecret := strings.TrimSpace(os.Getenv("AURA_STRIPE_WEBHOOK_SECRET")); webhookSecret != "" {
		extraRoutes = append(extraRoutes, httpx.Mount(
			http.MethodPost,
			"/webhooks/stripe",
			payment.NewWebhookHandler(payment.NewSQLWebhookService(pool), webhookSecret, nil),
		))
	}
	return newM4RouterWithServicesAndMiddlewareAndIdempotency(
		catalogService,
		designService,
		quoteService,
		cartService,
		addressService,
		checkoutService,
		protectedMiddleware,
		idempotencyMiddleware,
		extraRoutes...,
	)
}

type platformAttestationVerifier struct{}

func (platformAttestationVerifier) Verify(ctx context.Context, challenge nativeattestation.Challenge, proof string) error {
	switch challenge.Binding.Platform {
	case "ios":
		return platformattestation.AppleVerifier{}.Verify(ctx, challenge, proof)
	case "android":
		return platformattestation.GoogleVerifier{}.Verify(ctx, challenge, proof)
	default:
		return nativeattestation.ErrForbidden
	}
}

func newM3RouterWithServices(
	catalogService *catalog.Service,
	designService *design.Service,
	quoteService *quote.Service,
	cartService *cart.Service,
) http.Handler {
	return newM3RouterWithServicesAndMiddleware(
		catalogService,
		designService,
		quoteService,
		cartService,
		nil,
	)
}

func newM3RouterWithServicesAndMiddleware(
	catalogService *catalog.Service,
	designService *design.Service,
	quoteService *quote.Service,
	cartService *cart.Service,
	protectedMiddleware func(http.Handler) http.Handler,
) http.Handler {
	return newM3RouterWithServicesAndMiddlewareAndIdempotency(
		catalogService,
		designService,
		quoteService,
		cartService,
		protectedMiddleware,
		nil,
	)
}

func newM3RouterWithServicesAndMiddlewareAndIdempotency(
	catalogService *catalog.Service,
	designService *design.Service,
	quoteService *quote.Service,
	cartService *cart.Service,
	protectedMiddleware func(http.Handler) http.Handler,
	idempotencyMiddleware func(http.Handler) http.Handler,
) http.Handler {
	options := []httpx.RouterOption{catalog.Routes(catalogService)}
	designRoutes := design.Routes(designService)
	quoteRoutes := quote.Routes(quoteService)
	cartRoutes := cart.Routes(cartService)
	if protectedMiddleware != nil {
		designRoutes = withMiddleware(designRoutes, idempotencyMiddleware)
		quoteRoutes = withMiddleware(quoteRoutes, idempotencyMiddleware)
		cartRoutes = withMiddleware(cartRoutes, idempotencyMiddleware)
		designRoutes = protected(designRoutes, protectedMiddleware)
		quoteRoutes = protected(quoteRoutes, protectedMiddleware)
		cartRoutes = protected(cartRoutes, protectedMiddleware)
	}
	options = append(options, designRoutes, quoteRoutes, cartRoutes)
	return httpx.NewRouter(options...)
}

func newM4RouterWithServicesAndMiddleware(
	catalogService *catalog.Service,
	designService *design.Service,
	quoteService *quote.Service,
	cartService *cart.Service,
	addressService *order.ShippingAddressService,
	checkoutService order.CheckoutOperations,
	protectedMiddleware func(http.Handler) http.Handler,
	extraRoutes ...httpx.RouterOption,
) http.Handler {
	return newM4RouterWithServicesAndMiddlewareAndIdempotency(
		catalogService,
		designService,
		quoteService,
		cartService,
		addressService,
		checkoutService,
		protectedMiddleware,
		nil,
		extraRoutes...,
	)
}

func newM4RouterWithServicesAndMiddlewareAndIdempotency(
	catalogService *catalog.Service,
	designService *design.Service,
	quoteService *quote.Service,
	cartService *cart.Service,
	addressService *order.ShippingAddressService,
	checkoutService order.CheckoutOperations,
	protectedMiddleware func(http.Handler) http.Handler,
	idempotencyMiddleware func(http.Handler) http.Handler,
	extraRoutes ...httpx.RouterOption,
) http.Handler {
	options := []httpx.RouterOption{catalog.Routes(catalogService)}
	designRoutes := design.Routes(designService)
	quoteRoutes := quote.Routes(quoteService)
	cartRoutes := cart.Routes(cartService)
	addressRoutes := order.ShippingAddressRoutes(addressService)
	checkoutRoutes := order.CheckoutActionRoutes(checkoutService)
	if protectedMiddleware != nil {
		designRoutes = withMiddleware(designRoutes, idempotencyMiddleware)
		quoteRoutes = withMiddleware(quoteRoutes, idempotencyMiddleware)
		cartRoutes = withMiddleware(cartRoutes, idempotencyMiddleware)
		addressRoutes = withMiddleware(addressRoutes, idempotencyMiddleware)
		designRoutes = protected(designRoutes, protectedMiddleware)
		quoteRoutes = protected(quoteRoutes, protectedMiddleware)
		cartRoutes = protected(cartRoutes, protectedMiddleware)
		addressRoutes = protected(addressRoutes, protectedMiddleware)
		checkoutRoutes = protected(checkoutRoutes, protectedMiddleware)
	}
	options = append(options, designRoutes, quoteRoutes, cartRoutes, addressRoutes, checkoutRoutes)
	options = append(options, extraRoutes...)
	return httpx.NewRouter(options...)
}

func authenticatedUserID(ctx context.Context) (int64, bool) {
	user, ok := auth.UserFromContext(ctx)
	if !ok || user == nil {
		return 0, false
	}
	return user.ID, true
}

func withMiddleware(option httpx.RouterOption, middleware func(http.Handler) http.Handler) httpx.RouterOption {
	if middleware == nil {
		return option
	}
	return func(router *chi.Mux) {
		wrapped, ok := router.With(middleware).(*chi.Mux)
		if !ok {
			panic("chi router.With returned unexpected router type")
		}
		option(wrapped)
	}
}

func protected(option httpx.RouterOption, middleware func(http.Handler) http.Handler) httpx.RouterOption {
	return func(router *chi.Mux) {
		if middleware == nil {
			option(router)
			return
		}
		protectedRouter, ok := router.With(middleware).(*chi.Mux)
		if !ok {
			panic("chi router.With returned unexpected router type")
		}
		option(protectedRouter)
	}
}

func jwtPublicKeyFromEnv() (*rsa.PublicKey, error) {
	raw := strings.TrimSpace(os.Getenv("AURA_JWT_PUBLIC_KEY_PEM"))
	if raw == "" {
		return nil, nil
	}
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, fmt.Errorf("AURA_JWT_PUBLIC_KEY_PEM is not PEM")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	publicKey, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("public key must be RSA")
	}
	return publicKey, nil
}
