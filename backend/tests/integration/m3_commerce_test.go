package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/cart"
	"github.com/zhangxiuzi/crystal/backend/internal/design"
	"github.com/zhangxiuzi/crystal/backend/internal/quote"
)

func TestM3SQLCommerceFlow(t *testing.T) {
	container := fmt.Sprintf("aura-m3-sql-%d", time.Now().UnixNano())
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

	ownerPublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	otherPublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe")
	filePublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd")
	stonePublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	seedStatements := []struct {
		query string
		args  []any
	}{
		{
			query: `INSERT INTO users (public_id, clerk_user_id) VALUES ($1, 'm3-owner'), ($2, 'm3-other')`,
			args:  []any{ownerPublicID, otherPublicID},
		},
		{
			query: `INSERT INTO uploaded_files (
				public_id, user_id, object_key, content_type, content_length, sha256,
				status, expires_at, uploaded_at
			) VALUES ($1, 1, 'm3-image', 'image/png', 10, repeat('a', 64),
			          'uploaded', now() + interval '1 hour', now())`,
			args: []any{filePublicID},
		},
		{
			query: `INSERT INTO stones (public_id, sku, name, inventory_mode, image_file_id)
				VALUES ($1, 'm3-stone', 'M3 Stone', 'finite', 1)`,
			args: []any{stonePublicID},
		},
		{
			query: `INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
				VALUES (1, 'USD', 100, now())`,
		},
		{
			query: `INSERT INTO inventory (stone_id, on_hand) VALUES (1, 100)`,
		},
	}
	for _, statement := range seedStatements {
		if _, err := pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seed M3 data: %v", err)
		}
	}

	designService := design.NewService(design.NewSQLRepository(pool))
	savedDesign, err := designService.Create(ctx, 1, design.DesignInput{
		BeadSizeMM: 8,
		WristCM:    18,
		Items: []design.DesignItem{{
			StoneID:   stonePublicID,
			Position:  1,
			BeadCount: 3,
		}},
	})
	if err != nil {
		t.Fatalf("create design: %v", err)
	}
	if _, err := designService.Get(ctx, 2, savedDesign.PublicID); !errors.Is(err, design.ErrDesignNotFound) {
		t.Fatalf("cross-user design read error = %v, want ErrDesignNotFound", err)
	}

	quoteService := quote.NewService(quote.NewSQLRepository(pool))
	savedQuote, err := quoteService.CreateDesignQuote(ctx, 1, savedDesign.PublicID)
	if err != nil {
		t.Fatalf("create quote: %v", err)
	}
	if savedQuote.SubtotalCents != 300 || savedQuote.TotalCents != 300 {
		t.Fatalf("quote total = %d/%d, want 300/300", savedQuote.SubtotalCents, savedQuote.TotalCents)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE stone_prices SET active_to = now()
		WHERE stone_id = 1 AND active_to IS NULL
	`); err != nil {
		t.Fatalf("close active price: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
		VALUES (1, 'USD', 900, now())
	`); err != nil {
		t.Fatalf("insert replacement price: %v", err)
	}
	reloadedQuote, err := quoteService.Get(ctx, 1, savedQuote.PublicID)
	if err != nil {
		t.Fatalf("reload quote: %v", err)
	}
	if reloadedQuote.SubtotalCents != 300 || reloadedQuote.Items[0].UnitPriceCents != 100 {
		t.Fatalf("quote snapshot changed after repricing: %+v", reloadedQuote)
	}
	if _, err := quoteService.Get(ctx, 2, savedQuote.PublicID); !errors.Is(err, quote.ErrQuoteNotFound) {
		t.Fatalf("cross-user quote read error = %v, want ErrQuoteNotFound", err)
	}

	cartService := cart.NewService(cart.NewSQLRepository(pool))
	savedCart, err := cartService.Replace(ctx, 1, []uuid.UUID{savedQuote.PublicID})
	if err != nil {
		t.Fatalf("replace cart: %v", err)
	}
	if len(savedCart.Items) != 1 || savedCart.Items[0].QuoteID != savedQuote.PublicID {
		t.Fatalf("cart items = %+v, want saved quote", savedCart.Items)
	}
	if _, err := cartService.Replace(ctx, 2, []uuid.UUID{savedQuote.PublicID}); !errors.Is(err, cart.ErrQuoteNotOwned) {
		t.Fatalf("cross-user cart replace error = %v, want ErrQuoteNotOwned", err)
	}
	reloadedCart, err := cartService.Get(ctx, 1)
	if err != nil {
		t.Fatalf("reload cart: %v", err)
	}
	if reloadedCart.PublicID != savedCart.PublicID || len(reloadedCart.Items) != 1 {
		t.Fatalf("reloaded cart = %+v, want one persisted item", reloadedCart)
	}
}
