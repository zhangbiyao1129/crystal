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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/auth"
	"github.com/zhangxiuzi/crystal/backend/internal/cart"
	"github.com/zhangxiuzi/crystal/backend/internal/catalog"
	"github.com/zhangxiuzi/crystal/backend/internal/design"
	"github.com/zhangxiuzi/crystal/backend/internal/fulfillment"
	"github.com/zhangxiuzi/crystal/backend/internal/nativeattestation"
	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/payment"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/httpx"
	platformattestation "github.com/zhangxiuzi/crystal/backend/internal/platform/providers/attestation"
	"github.com/zhangxiuzi/crystal/backend/internal/platform/providers/tax"
	"github.com/zhangxiuzi/crystal/backend/internal/quote"
)

func main() {
	address := os.Getenv("AURA_HTTP_ADDRESS")
	if address == "" {
		address = ":8080"
	}

	handler := httpx.NewRouter()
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

		publicKey, err := jwtPublicKeyFromEnv()
		if err != nil {
			pool.Close()
			log.Fatalf("JWT public key: %v", err)
		}
		handler = newM4RouterWithPool(pool, publicKey)
	}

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
	return newM3RouterWithServicesAndMiddleware(
		catalogService,
		designService,
		quoteService,
		cartService,
		protectedMiddleware,
	)
}

func newM4RouterWithPool(pool *pgxpool.Pool, publicKey *rsa.PublicKey) http.Handler {
	catalogService := catalog.NewService(catalog.NewSQLRepository(pool))
	designService := design.NewService(design.NewSQLRepository(pool))
	quoteService := quote.NewService(quote.NewSQLRepository(pool))
	cartService := cart.NewService(cart.NewSQLRepository(pool))
	addressService := order.NewShippingAddressService(order.NewSQLShippingAddressRepository(pool))
	checkoutService := order.NewSQLCheckoutService(pool, tax.StripeAdapter{}, nil, nil)
	attestationService := nativeattestation.NewService(platformAttestationVerifier{}, nil)
	checkoutService.SetNativeAttestationConsumer(func(ctx context.Context, token string, association order.NativeAssociation) error {
		return attestationService.Consume(ctx, token, nativeattestation.Binding{
			UserID:       association.UserID,
			BuildID:      association.BuildID,
			Platform:     association.Platform,
			DeviceIDHash: association.DeviceIDHash,
			Physical:     association.Physical,
		})
	})

	var protectedMiddleware func(http.Handler) http.Handler
	if publicKey != nil {
		protectedMiddleware = auth.Middleware(auth.NewVerifier(publicKey), pool)
	}
	extraRoutes := make([]httpx.RouterOption, 0, 6)
	extraRoutes = append(extraRoutes,
		protected(fulfillment.Routes(fulfillment.NewSQLService(pool)), protectedMiddleware),
		protected(payment.RefundRoutes(payment.NewSQLRefundService(pool)), protectedMiddleware),
		protected(nativeattestation.Routes(attestationService), protectedMiddleware),
		protected(order.OrderRoutes(order.NewSQLOrderQueryService(pool)), protectedMiddleware),
	)
	if webhookSecret := strings.TrimSpace(os.Getenv("AURA_STRIPE_WEBHOOK_SECRET")); webhookSecret != "" {
		extraRoutes = append(extraRoutes, httpx.Mount(
			http.MethodPost,
			"/webhooks/stripe",
			payment.NewWebhookHandler(payment.NewSQLWebhookService(pool), webhookSecret, nil),
		))
	}
	return newM4RouterWithServicesAndMiddleware(
		catalogService,
		designService,
		quoteService,
		cartService,
		addressService,
		checkoutService,
		protectedMiddleware,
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
	options := []httpx.RouterOption{catalog.Routes(catalogService)}
	designRoutes := design.Routes(designService)
	quoteRoutes := quote.Routes(quoteService)
	cartRoutes := cart.Routes(cartService)
	if protectedMiddleware != nil {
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
	options := []httpx.RouterOption{catalog.Routes(catalogService)}
	designRoutes := design.Routes(designService)
	quoteRoutes := quote.Routes(quoteService)
	cartRoutes := cart.Routes(cartService)
	addressRoutes := order.CheckoutRoutes(addressService, checkoutService)
	if protectedMiddleware != nil {
		designRoutes = protected(designRoutes, protectedMiddleware)
		quoteRoutes = protected(quoteRoutes, protectedMiddleware)
		cartRoutes = protected(cartRoutes, protectedMiddleware)
		addressRoutes = protected(addressRoutes, protectedMiddleware)
	}
	options = append(options, designRoutes, quoteRoutes, cartRoutes, addressRoutes)
	options = append(options, extraRoutes...)
	return httpx.NewRouter(options...)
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
