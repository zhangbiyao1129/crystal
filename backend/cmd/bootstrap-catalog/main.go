// Command bootstrap-catalog idempotently seeds the non-production Web catalog
// with placeholder uploaded files, active stones, prices and inventory.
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

	// 2. 旧占位晶石不再作为 Web 目录展示。
	if _, err := tx.Exec(ctx, `UPDATE stones SET active=false WHERE sku='aura-bootstrap-stone'`); err != nil {
		log.Fatalf("deactivate legacy stone: %v", err)
	}

	// 3. Web 页面使用的六个 SKU；每个条目均通过唯一 object_key 幂等创建。
	catalog := []struct {
		sku   string
		name  string
		price int64
	}{
		{sku: "aqua", name: "Amazonite", price: 1200},
		{sku: "clear", name: "Clear Quartz", price: 1000},
		{sku: "citrine", name: "Citrine", price: 1400},
		{sku: "rose", name: "Rose Quartz", price: 1100},
		{sku: "smoky", name: "Smoky Quartz", price: 1300},
		{sku: "amethyst", name: "Amethyst", price: 1300},
	}
	for _, item := range catalog {
		objectKey := "aura-bootstrap-" + item.sku
		if _, err := tx.Exec(ctx,
			`INSERT INTO uploaded_files (public_id, user_id, object_key, content_type, content_length, sha256, status, expires_at, uploaded_at)
			 VALUES ($1, $2, $3, 'image/png', 1024, $4, 'uploaded', now() + interval '100 years', now())
			 ON CONFLICT (object_key) DO NOTHING`, newV7(), userID, objectKey, strings.Repeat("a", 63)+string(item.sku[0])); err != nil {
			log.Fatalf("uploaded file %s: %v", item.sku, err)
		}
		var fileID, stoneID int64
		if err := tx.QueryRow(ctx, `SELECT id FROM uploaded_files WHERE object_key=$1`, objectKey).Scan(&fileID); err != nil {
			log.Fatalf("file id %s: %v", item.sku, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO stones (public_id, sku, name, active, inventory_mode, image_file_id)
			 VALUES ($1, $2, $3, true, 'finite', $4)
			 ON CONFLICT (sku) DO UPDATE SET active=true, name=EXCLUDED.name, image_file_id=EXCLUDED.image_file_id`,
			newV7(), item.sku, item.name, fileID); err != nil {
			log.Fatalf("stone %s: %v", item.sku, err)
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM stones WHERE sku=$1`, item.sku).Scan(&stoneID); err != nil {
			log.Fatalf("stone id %s: %v", item.sku, err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE stone_prices SET active_to=now()
			 WHERE stone_id=$1 AND currency='USD' AND active_to IS NULL AND unit_price_cents<>$2`,
			stoneID, item.price); err != nil {
			log.Fatalf("close old price %s: %v", item.sku, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
			 SELECT $1, 'USD', $2, now()
			 WHERE NOT EXISTS (SELECT 1 FROM stone_prices WHERE stone_id=$1 AND currency='USD' AND active_to IS NULL)`,
			stoneID, item.price); err != nil {
			log.Fatalf("price %s: %v", item.sku, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO inventory (stone_id, on_hand) VALUES ($1, 100) ON CONFLICT (stone_id) DO NOTHING`,
			stoneID); err != nil {
			log.Fatalf("inventory %s: %v", item.sku, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("commit: %v", err)
	}
}
