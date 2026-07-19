// Command bootstrap-catalog idempotently seeds one non-production placeholder
// uploaded_file plus an active stone (price + inventory) used by later T04 tests.
package main

import (
	"context"
	"log"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func newV7() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		log.Fatalf("uuidv7: %v", err)
	}
	return id
}

func main() {
	if os.Getenv("AURA_BOOTSTRAP_CONFIRM") != "bootstrap-catalog" {
		log.Fatal("AURA_BOOTSTRAP_CONFIRM must equal bootstrap-catalog")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, strings.TrimSpace(os.Getenv("DATABASE_URL")))
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		log.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx)

	// 1. 归属用户（系统用户），clerk_user_id 唯一保证幂等。
	if _, err := tx.Exec(ctx,
		`INSERT INTO users (public_id, clerk_user_id, email, role)
		 VALUES ($1, 'aura-bootstrap-system', 'system@aura.local', 'operator')
		 ON CONFLICT (clerk_user_id) DO NOTHING`, newV7()); err != nil {
		log.Fatalf("owner user: %v", err)
	}
	var userID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE clerk_user_id='aura-bootstrap-system'`).Scan(&userID); err != nil {
		log.Fatalf("owner id: %v", err)
	}

	// 2. 占位 uploaded_file（object_key 唯一保证幂等）。
	if _, err := tx.Exec(ctx,
		`INSERT INTO uploaded_files (public_id, user_id, object_key, content_type, content_length, sha256, status, expires_at, uploaded_at)
		 VALUES ($1, $2, 'aura-bootstrap-placeholder', 'image/png', 1024, $3, 'uploaded', now() + interval '100 years', now())
		 ON CONFLICT (object_key) DO NOTHING`, newV7(), userID, strings.Repeat("a", 64)); err != nil {
		log.Fatalf("uploaded file: %v", err)
	}
	var fileID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM uploaded_files WHERE object_key='aura-bootstrap-placeholder'`).Scan(&fileID); err != nil {
		log.Fatalf("file id: %v", err)
	}

	// 3. active stone（sku 唯一保证幂等）。
	if _, err := tx.Exec(ctx,
		`INSERT INTO stones (public_id, sku, name, active, inventory_mode, image_file_id)
		 VALUES ($1, 'aura-bootstrap-stone', 'Placeholder Stone', true, 'finite', $2)
		 ON CONFLICT (sku) DO NOTHING`, newV7(), fileID); err != nil {
		log.Fatalf("stone: %v", err)
	}
	var stoneID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM stones WHERE sku='aura-bootstrap-stone'`).Scan(&stoneID); err != nil {
		log.Fatalf("stone id: %v", err)
	}

	// 4. 有效价格（one_open_stone_price_per_currency 部分唯一）。
	if _, err := tx.Exec(ctx,
		`INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
		 SELECT $1, 'USD', 2500, now()
		 WHERE NOT EXISTS (SELECT 1 FROM stone_prices WHERE stone_id=$1 AND currency='USD' AND active_to IS NULL)`,
		stoneID); err != nil {
		log.Fatalf("price: %v", err)
	}

	// 5. 库存（stone_id 主键保证幂等）。
	if _, err := tx.Exec(ctx,
		`INSERT INTO inventory (stone_id, on_hand) VALUES ($1, 100) ON CONFLICT (stone_id) DO NOTHING`,
		stoneID); err != nil {
		log.Fatalf("inventory: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("commit: %v", err)
	}
}
