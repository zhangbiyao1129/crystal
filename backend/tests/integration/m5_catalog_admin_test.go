package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/zhangxiuzi/crystal/backend/internal/catalog"
)

func TestM5SQLStoneRequiresVerifiedOwnedUpload(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	pendingFileID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO uploaded_files (
			public_id, user_id, object_key, content_type, content_length, sha256, expires_at
		) VALUES ($1, $2, 'm5-pending-image', 'image/png', 10, repeat('b', 64), now() + interval '1 hour')
	`, pendingFileID, fixture.userID); err != nil {
		t.Fatalf("seed pending upload: %v", err)
	}

	_, err := catalog.NewSQLAdminService(env.pool).CreateStone(
		context.Background(),
		catalog.AdminActor{UserID: fixture.userID, Role: "admin"},
		catalog.StoneInput{
			SKU: "m5-pending-stone", Name: "Pending Stone", InventoryMode: "finite",
			UnitPriceCents: 2500, Active: true, ImageFileID: pendingFileID,
		},
	)
	if !errors.Is(err, catalog.ErrImageFileNotReady) {
		t.Fatalf("pending upload error = %v, want ErrImageFileNotReady", err)
	}
	if got := queryM4Int(t, env.pool, "SELECT count(*) FROM stones WHERE sku = 'm5-pending-stone'"); got != 0 {
		t.Fatalf("created pending-upload stones = %d, want 0", got)
	}
}

func TestM5SQLPriceChangeClosesPreviousInterval(t *testing.T) {
	env := newM4TestEnv(t)
	fixture := seedM4Fixture(t, env.pool, 10)
	var imageFileID uuid.UUID
	if err := env.pool.QueryRow(context.Background(), `
		SELECT public_id FROM uploaded_files WHERE user_id = $1 ORDER BY id LIMIT 1
	`, fixture.userID).Scan(&imageFileID); err != nil {
		t.Fatalf("load owned image: %v", err)
	}
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
		VALUES ($1, 'USD', 2500, now() - interval '1 hour')
	`, fixture.stoneID); err != nil {
		t.Fatalf("seed old price: %v", err)
	}

	result, err := catalog.NewSQLAdminService(env.pool).UpdateStone(
		context.Background(),
		catalog.AdminActor{UserID: fixture.userID, Role: "admin"},
		fixture.stonePublicID,
		catalog.StoneInput{
			SKU: "m4-sql-stone", Name: "Renamed Stone", InventoryMode: "finite",
			UnitPriceCents: 3000, Active: true, ImageFileID: imageFileID,
		},
	)
	if err != nil {
		t.Fatalf("update stone price: %v", err)
	}
	if result.UnitPriceCents != 3000 || result.Name != "Renamed Stone" {
		t.Fatalf("updated stone = %+v, want price 3000 and renamed", result)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM stone_prices
		WHERE stone_id = $1 AND active_to IS NOT NULL AND unit_price_cents = 2500
	`, fixture.stoneID); got != 1 {
		t.Fatalf("closed old price rows = %d, want 1", got)
	}
	if got := queryM4Int(t, env.pool, `
		SELECT count(*) FROM stone_prices
		WHERE stone_id = $1 AND active_to IS NULL AND unit_price_cents = 3000
	`, fixture.stoneID); got != 1 {
		t.Fatalf("active new price rows = %d, want 1", got)
	}
}
